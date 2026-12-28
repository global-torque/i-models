package logs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/global-torque/go-common/context/v2/keys"
	"github.com/global-torque/go-common/db/v2"
	"github.com/global-torque/go-common/httputils/v2/loghttp"
)

type httpObserver struct {
	repo          db.Repository
	service       ServicesT
	appLabel      string
	model         ObjectType
	objectID      string
	finishTimeout time.Duration
	log           LogLog
	started       bool
}

// NewHTTPObserver creates an observer for one outbound HTTP attempt.
// The caller must provide a positive finishTimeout and a redaction policy.
func NewHTTPObserver(repo db.Repository, service ServicesT, appLabel string, model ObjectType, objectID string, finishTimeout time.Duration) loghttp.Observer {
	return &httpObserver{repo: repo, service: service, appLabel: appLabel, model: model, objectID: objectID, finishTimeout: finishTimeout}
}

func (o *httpObserver) Start(ctx context.Context, event loghttp.Event) error {
	if o.finishTimeout <= 0 {
		return errors.New("HTTP observer finish timeout must be positive")
	}
	contentID, err := GetContentID(ctx, o.repo, o.appLabel, o.model)
	if err != nil {
		return fmt.Errorf("resolve content type: %w", err)
	}
	path := ""
	if event.URL != "" {
		parsed, err := url.Parse(event.URL)
		if err != nil {
			return errors.New("invalid sanitized request URL")
		}
		path = parsed.EscapedPath()
	}
	data, err := eventData(event)
	if err != nil {
		return err
	}
	headers := event.Header
	if headers == nil {
		headers = http.Header{}
	}
	requestID, _ := ctx.Value(keys.RequestID).(string)
	msgID, _ := ctx.Value(keys.MSGID).(string)
	err = insertRequest(ctx, o.repo, &o.log, o.service, LogTypeTOutcoming, contentID, o.objectID, path, time.Now(), requestID, headers, data, msgID)
	if err != nil {
		return fmt.Errorf("insert HTTP log: %w", err)
	}
	o.started = true
	return nil
}

func (o *httpObserver) Finish(ctx context.Context, event loghttp.Event) error {
	if !o.started {
		return errors.New("HTTP log was not inserted")
	}
	data, err := eventData(event)
	if err != nil {
		return err
	}
	headers := event.Header
	if headers == nil {
		headers = http.Header{}
	}
	status := 0
	if event.StatusCode != nil {
		status = *event.StatusCode
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), o.finishTimeout)
	defer cancel()
	tag, err := updateResponse(finishCtx, o.repo, &o.log, status, headers, data)
	if err != nil {
		return fmt.Errorf("update HTTP log: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return errors.New("HTTP log update affected no rows")
	}
	return nil
}

func eventData(event loghttp.Event) ([]byte, error) {
	if event.BodyOmitted || event.BodyOmission != "" || event.ErrorType != "" || event.TransportFailed {
		return json.Marshal(map[string]any{
			"body_omission": event.BodyOmission,
			"error":         event.Error,
			"type":          event.ErrorType,
			"timeout":       event.Timeout,
			"canceled":      event.Canceled,
		})
	}
	if json.Valid(event.Body) {
		return event.Body, nil
	}
	return json.Marshal(string(event.Body))
}
