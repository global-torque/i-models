# `logs`

This package models provider/API audit records in `log_logs`. `LogLog` is the
persistent row, `ServicesT` identifies the external integration, `LogTypeT`
classifies request direction, and `ObjectType` identifies the related Django
content type.

The main APIs are:

- `LogHttpRequest` for an incoming HTTP request record;
- `NewHTTPObserver` for one redacted outbound `loghttp` attempt;
- `(*LogLog).LogRequest` / `LogResponse` hooks for HTTP clients;
- `(*LogLog).UpdateLog` to attach the response;
- `CreateRawEntry` for already-normalized provider request/response data;
- `GetContentID` to resolve an app-label/model pair through Django
  `django_content_type`.

`evm-api`, `wallet-api`, `payment-api`, `escrow-api`, `kyc-api`, `esign-api`,
and `email-worker` import this package for integration auditing or content-type
resolution.

Request/response bodies and headers can contain authorization data, personal
information, signatures, or provider secrets. Callers must redact before
passing them here and apply an appropriate retention/access policy; this
package normalizes JSON but does not perform general secret redaction.

For `NewHTTPObserver`, configure `loghttp.New` with a fresh observer per attempt, a provider-specific redactor, capture limits, and a positive finish timeout. The observer inserts before the request and updates the same row after the response, even if the request context was canceled. It stores only the escaped URL path, not the query. The transport reports observer failures through its fixed-stage diagnostic callback and does not retry or change the HTTP result. Place it inside provider middleware so it observes responses before provider validation.

The observer integration tests are opt-in. Set `I_MODELS_LOG_TEST_DATABASE_URL` only to a disposable PostgreSQL database with the application schema and required content types, then run `go test ./logs`. Do not point these tests at a production database.

See the [root guide](../README.md) for shared-model boundaries.
