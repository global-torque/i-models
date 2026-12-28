package logs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/global-torque/go-common/httputils/v2/loghttp"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type observerTransport func(*http.Request) (*http.Response, error)

func (f observerTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func observerPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("I_MODELS_LOG_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set I_MODELS_LOG_TEST_DATABASE_URL for disposable PostgreSQL integration tests")
	}
	pool, err := pgxpool.New(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestHTTPObserverPersistsBeforeSendAndCorrelatesConcurrentAttempts(t *testing.T) {
	pool := observerPool(t)
	runID := uuid.NewString()
	entered := make(chan string, 2)
	release := make(chan struct{})
	base := observerTransport(func(r *http.Request) (*http.Response, error) {
		entered <- r.URL.Path
		<-release
		body := `{"result":"` + strings.TrimPrefix(r.URL.Path, "/") + `"}`
		return &http.Response{StatusCode: http.StatusCreated, Header: http.Header{"X-Public": {"response"}}, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body)), Request: r}, nil
	})
	transport, err := loghttp.New(base, loghttp.Config{
		NewObserver: func() loghttp.Observer {
			return NewHTTPObserver(pool, ServicesTTurnkey, "accounts", ObjectProfile, runID, time.Second)
		},
		Redact: func(e loghttp.Event) (loghttp.Fields, error) {
			e.Header.Del("X-Secret")
			e.Body = []byte(strings.ReplaceAll(string(e.Body), "body-secret", "redacted"))
			return e.Fields, nil
		},
		RequestLimit: 1024, MetadataLimit: 4096,
		ResponseLimit: func(int) int64 { return 1024 },
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for _, name := range []string{"one", "two"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := requestContext(runID+"-"+name, "message-"+name)
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.test/"+name+"?credential=secret", strings.NewReader(`{"value":"body-secret"}`))
			if err != nil {
				t.Error(err)
				return
			}
			req.Header.Set("X-Secret", "header-secret")
			resp, err := transport.RoundTrip(req)
			if err != nil {
				t.Error(err)
				return
			}
			if err := resp.Body.Close(); err != nil {
				t.Error(err)
			}
		}()
	}
	<-entered
	<-entered
	var count int
	err = pool.QueryRow(t.Context(), `SELECT count(*) FROM log_logs WHERE object_id=$1 AND status_code=0`, runID).Scan(&count)
	close(release)
	wg.Wait()
	if err != nil || count != 2 {
		t.Fatalf("pre-send rows = %d, error = %v; want 2", count, err)
	}
	rows, err := pool.Query(t.Context(), `SELECT path, request_id, msg_id, status_code, request_headers::text, request_data::text, response_headers::text, response_data::text, service::text, type::text FROM log_logs WHERE object_id=$1`, runID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var path, requestID, msgID, requestHeaders, requestData, responseHeaders, responseData, service, direction string
		var status int
		if err := rows.Scan(&path, &requestID, &msgID, &status, &requestHeaders, &requestData, &responseHeaders, &responseData, &service, &direction); err != nil {
			t.Fatal(err)
		}
		name := strings.TrimPrefix(path, "/")
		if (name != "one" && name != "two") || seen[name] || requestID != runID+"-"+name || msgID != "message-"+name ||
			status != http.StatusCreated || service != "turnkey" || direction != "outcoming" ||
			!strings.Contains(responseData, name) || !strings.Contains(responseHeaders, "response") ||
			!strings.Contains(requestData, "redacted") || strings.Contains(requestData+requestHeaders+path, "secret") {
			t.Errorf("unexpected row: path=%q request=%q msg=%q status=%d headers=%s data=%s responseHeaders=%s response=%s service=%s type=%s", path, requestID, msgID, status, requestHeaders, requestData, responseHeaders, responseData, service, direction)
		}
		seen[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 {
		t.Fatalf("correlated rows = %v", seen)
	}
}

func TestHTTPObserverPersistsCanceledDiagnostic(t *testing.T) {
	pool := observerPool(t)
	id := uuid.NewString()
	ctx, cancel := context.WithCancel(requestContext("request-"+id, "message-"+id))
	defer cancel()
	transport, err := loghttp.New(observerTransport(func(*http.Request) (*http.Response, error) {
		cancel()
		return nil, context.Canceled
	}), loghttp.Config{
		NewObserver: func() loghttp.Observer {
			return NewHTTPObserver(pool, ServicesTTurnkey, "accounts", ObjectProfile, id, time.Second)
		},
		Redact: func(e loghttp.Event) (loghttp.Fields, error) {
			if e.TransportFailed {
				e.Error = "sanitized failure"
			}
			return e.Fields, nil
		},
		RequestLimit: 1024, MetadataLimit: 4096,
		ResponseLimit: func(int) int64 { return 1024 },
	})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://example.test/a%2Fb?secret=hidden", strings.NewReader(`{"safe":true}`))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := transport.RoundTrip(req)
	if resp != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("response=%v error=%v, want cancellation", resp, err)
	}
	var path, response, headers string
	var status int
	if err := pool.QueryRow(t.Context(), `SELECT path, status_code, response_data::text, response_headers::text FROM log_logs WHERE object_id=$1`, id).Scan(&path, &status, &response, &headers); err != nil {
		t.Fatal(err)
	}
	var diagnostic map[string]any
	if err := json.Unmarshal([]byte(response), &diagnostic); err != nil {
		t.Fatalf("diagnostic JSON %q: %v", response, err)
	}
	var responseHeaders map[string]any
	if err := json.Unmarshal([]byte(headers), &responseHeaders); err != nil {
		t.Fatalf("response headers JSON %q: %v", headers, err)
	}
	if path != "/a%2Fb" || status != 0 || len(responseHeaders) != 0 ||
		diagnostic["body_omission"] != string(loghttp.BodyAbsent) ||
		diagnostic["error"] != "sanitized failure" || diagnostic["type"] != fmt.Sprintf("%T", context.Canceled) ||
		diagnostic["timeout"] != false || diagnostic["canceled"] != true {
		t.Errorf("path=%q status=%d headers=%s diagnostic=%s", path, status, headers, response)
	}
}

type observerFailureRepo struct {
	logRepository
	exec      func(context.Context) (pgconn.CommandTag, error)
	execCalls int
}

func (r *observerFailureRepo) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	r.execCalls++
	return r.exec(ctx)
}

func TestHTTPObserverFailuresAndCanceledFinish(t *testing.T) {
	event := loghttp.Event{Fields: loghttp.Fields{URL: "https://example.test/a%2Fb?secret=x", Body: []byte(`{}`)}}
	t.Run("failed insert never updates", func(t *testing.T) {
		repo := &observerFailureRepo{logRepository: logRepository{rows: []pgx.Row{rowWithID(1), rowFunc(func(...any) error { return errors.New("insert failed") })}}}
		repo.exec = func(context.Context) (pgconn.CommandTag, error) {
			t.Error("updated after failed insert")
			return pgconn.CommandTag{}, nil
		}
		observer := NewHTTPObserver(repo, ServicesTTurnkey, "accounts", ObjectProfile, "42", time.Second)
		if err := observer.Start(context.Background(), event); err == nil {
			t.Fatal("expected insert failure")
		}
		_ = observer.Finish(context.Background(), loghttp.Event{})
	})
	for _, tc := range []struct {
		name    string
		exec    func(context.Context) (pgconn.CommandTag, error)
		wantErr error
	}{
		{"zero rows", func(context.Context) (pgconn.CommandTag, error) { return pgconn.NewCommandTag("UPDATE 0"), nil }, nil},
		{"database error", func(context.Context) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, errors.New("write failed")
		}, nil},
		{"bounded canceled finish", func(ctx context.Context) (pgconn.CommandTag, error) {
			if ctx.Err() != nil || ctx.Value(observerContextKey{}) != "preserved" {
				t.Errorf("finish context lost value or inherited cancellation")
			}
			select {
			case <-ctx.Done():
				return pgconn.CommandTag{}, ctx.Err()
			case <-time.After(time.Second):
				t.Error("finish context did not expire")
				return pgconn.CommandTag{}, errors.New("finish context did not expire")
			}
		}, context.DeadlineExceeded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &observerFailureRepo{logRepository: logRepository{rows: []pgx.Row{rowWithID(1), rowWithID(2)}}, exec: tc.exec}
			observer := NewHTTPObserver(repo, ServicesTTurnkey, "accounts", ObjectProfile, "42", 50*time.Millisecond)
			ctx, cancel := context.WithCancel(context.WithValue(context.Background(), observerContextKey{}, "preserved"))
			if err := observer.Start(ctx, event); err != nil {
				cancel()
				t.Fatal(err)
			}
			cancel()
			err := observer.Finish(ctx, loghttp.Event{TransportFailed: true, Canceled: true})
			if err == nil {
				t.Error("expected finish error")
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Errorf("finish error = %v, want %v", err, tc.wantErr)
			}
			if repo.execCalls != 1 {
				t.Errorf("Exec calls = %d, want 1", repo.execCalls)
			}
		})
	}
}

type observerContextKey struct{}
