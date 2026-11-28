package transcodely

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
)

// FieldViolation describes a single field-level validation failure.
type FieldViolation struct {
	Field       string `json:"field"`
	Description string `json:"description"`
}

// Error is the base interface implemented by every typed error the SDK returns.
//
// All concrete error types (*APIConnectionError, *APIError, *AuthenticationError,
// *PermissionError, *NotFoundError, *ConflictError, *RateLimitError,
// *InvalidRequestError, *PreconditionError) embed *baseError, so a single
// errors.As(err, &target) check is enough for typed handling.
type Error interface {
	error
	// Code is the server-side machine-readable code (e.g. "validation_error").
	ErrorCode() string
	// RequestID is the `req_*` identifier the server returned in `X-Request-Id`,
	// or the empty string if absent.
	RequestID() string
}

type baseError struct {
	msg       string
	code      string
	typ       string
	httpCode  int
	requestID string
	errors    []FieldViolation
	cause     error
}

func (e *baseError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.code != "" && e.msg != "" {
		return fmt.Sprintf("transcodely: %s: %s", e.code, e.msg)
	}
	if e.msg != "" {
		return "transcodely: " + e.msg
	}
	return "transcodely: unknown error"
}

func (e *baseError) Unwrap() error     { return e.cause }
func (e *baseError) ErrorCode() string { return e.code }
func (e *baseError) RequestID() string { return e.requestID }
func (e *baseError) Type() string      { return e.typ }
func (e *baseError) HTTPStatus() int   { return e.httpCode }
func (e *baseError) Errors() []FieldViolation {
	if e == nil {
		return nil
	}
	return e.errors
}

// APIConnectionError indicates a network failure: DNS resolution, TLS handshake,
// connection refused, no HTTP response received.
type APIConnectionError struct{ baseError }

// APIError indicates a server-side internal error (5xx).
type APIError struct{ baseError }

// AuthenticationError indicates a 401: missing, invalid, revoked or expired API key.
type AuthenticationError struct{ baseError }

// PermissionError indicates a 403: authenticated but lacking permission.
type PermissionError struct{ baseError }

// NotFoundError indicates a 404: the requested resource was not found.
type NotFoundError struct{ baseError }

// ConflictError indicates a 409: already exists, idempotency conflict, slug taken.
type ConflictError struct{ baseError }

// RateLimitError indicates a 429: quota or rate limit exceeded. RetryAfter
// reflects the `Retry-After` response header.
//
// ErrorCode() tells the two apart. A rate limit (no code, "resource_exhausted",
// or a code naming a rate limit such as "watch_rate_limited") is retried by the
// client before it reaches you. A quota refusal ("limit_exceeded",
// "queue_limit_exceeded", ...) is returned on the first answer, because waiting
// does not clear it.
type RateLimitError struct {
	baseError
	RetryAfter time.Duration
}

// InvalidRequestError indicates a 400/422: request body or parameters invalid.
// Errors() returns the per-field violations from the server.
type InvalidRequestError struct{ baseError }

// PreconditionError indicates Connect code failed_precondition (HTTP 400 on
// the wire): the request is valid but the resource or account is in the wrong
// state, e.g. a job that is not cancelable, or a billing refusal such as
// billing_past_due.
type PreconditionError struct{ baseError }

// errorPayload mirrors the server JSON error envelope.
type errorPayload struct {
	Type    string           `json:"type,omitempty"`
	Code    string           `json:"code,omitempty"`
	Message string           `json:"message,omitempty"`
	Errors  []FieldViolation `json:"errors,omitempty"`
}

// fromConnectError converts a *connect.Error returned by the generated client
// into a typed SDK error.
func fromConnectError(err error) error {
	if err == nil {
		return nil
	}
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		return &APIConnectionError{baseError: baseError{
			msg:   err.Error(),
			cause: err,
		}}
	}

	base := baseError{
		msg:      connectErr.Message(),
		typ:      connectErr.Code().String(),
		httpCode: httpStatusForConnectCode(connectErr.Code()),
		cause:    err,
	}

	// Try to recover the structured error envelope from the message body.
	// Some servers return JSON in the message; fall back to plain text.
	if payload := parseErrorPayload(connectErr.Message()); payload != nil {
		base.code = payload.Code
		if payload.Type != "" {
			base.typ = payload.Type
		}
		base.errors = payload.Errors
		if payload.Message != "" {
			base.msg = payload.Message
		}
	}

	// The API sends its structured envelope as a transcodely.v1.ErrorDetails
	// Connect detail: the error type (validation_error, codec_error,
	// feature_error) or specific code, and per-field violations whose
	// descriptions read "[<code>] <message>".
	applyErrorDetails(&base, connectErr.Details())

	// Last, the `error-code` response header: the API stamps its stable
	// discriminator there on every error, and for refusals that carry no
	// ErrorDetails (limit_exceeded, queue_limit_exceeded, ...) it is the only
	// place the code travels.
	if base.code == "" && connectErr.Meta() != nil {
		base.code = connectErr.Meta().Get("error-code")
	}

	if connectErr.Meta() != nil {
		if rid := connectErr.Meta().Get("X-Request-Id"); rid != "" {
			base.requestID = rid
		}
	}

	switch connectErr.Code() {
	case connect.CodeUnauthenticated:
		return &AuthenticationError{baseError: base}
	case connect.CodePermissionDenied:
		return &PermissionError{baseError: base}
	case connect.CodeNotFound:
		return &NotFoundError{baseError: base}
	case connect.CodeAlreadyExists:
		return &ConflictError{baseError: base}
	case connect.CodeResourceExhausted:
		retryAfter := time.Duration(0)
		if connectErr.Meta() != nil {
			if v := connectErr.Meta().Get("Retry-After"); v != "" {
				if secs, err := strconv.Atoi(v); err == nil {
					retryAfter = time.Duration(secs) * time.Second
				}
			}
		}
		return &RateLimitError{baseError: base, RetryAfter: retryAfter}
	case connect.CodeInvalidArgument:
		return &InvalidRequestError{baseError: base}
	case connect.CodeFailedPrecondition:
		return &PreconditionError{baseError: base}
	case connect.CodeInternal, connect.CodeUnknown, connect.CodeDataLoss:
		return &APIError{baseError: base}
	case connect.CodeUnavailable, connect.CodeDeadlineExceeded, connect.CodeAborted:
		return &APIConnectionError{baseError: base}
	}
	return &APIError{baseError: base}
}

// applyErrorDetails fills code and field violations from the first
// transcodely.v1.ErrorDetails detail, without overriding values a JSON
// message envelope already set.
func applyErrorDetails(base *baseError, details []*connect.ErrorDetail) {
	for _, d := range details {
		msg, err := d.Value()
		if err != nil {
			continue
		}
		ed, ok := msg.(*v1.ErrorDetails)
		if !ok {
			continue
		}
		if base.code == "" {
			base.code = ed.GetCode()
		}
		if len(base.errors) == 0 {
			for _, fv := range ed.GetFieldViolations() {
				base.errors = append(base.errors, FieldViolation{
					Field:       fv.GetField(),
					Description: fv.GetDescription(),
				})
			}
		}
		return
	}
}

// wireErrorCode returns the machine-readable code an error carries, looked up
// in the same order fromConnectError uses: a JSON envelope in the message, a
// transcodely.v1.ErrorDetails detail, then the `error-code` header.
func wireErrorCode(connectErr *connect.Error) string {
	if payload := parseErrorPayload(connectErr.Message()); payload != nil && payload.Code != "" {
		return payload.Code
	}
	var base baseError
	applyErrorDetails(&base, connectErr.Details())
	if base.code != "" {
		return base.code
	}
	if connectErr.Meta() != nil {
		return connectErr.Meta().Get("error-code")
	}
	return ""
}

func parseErrorPayload(message string) *errorPayload {
	if len(message) == 0 || message[0] != '{' {
		return nil
	}
	var p errorPayload
	if err := json.Unmarshal([]byte(message), &p); err != nil {
		return nil
	}
	return &p
}

// httpStatusForConnectCode mirrors connect-go v1.18.1's connectCodeToHTTP, the
// table the API's transport uses, so HTTPStatus() reports the status the wire
// actually carried (failed_precondition is 400, canceled is 499).
// TestHTTPStatusForConnectCode_MatchesConnectGo pins it against connect-go.
func httpStatusForConnectCode(code connect.Code) int {
	switch code {
	case connect.CodeCanceled:
		return 499
	case connect.CodeUnknown, connect.CodeInternal, connect.CodeDataLoss:
		return 500
	case connect.CodeInvalidArgument, connect.CodeOutOfRange:
		return 400
	case connect.CodeDeadlineExceeded:
		return 504
	case connect.CodeNotFound:
		return 404
	case connect.CodeAlreadyExists, connect.CodeAborted:
		return 409
	case connect.CodePermissionDenied:
		return 403
	case connect.CodeResourceExhausted:
		return 429
	case connect.CodeFailedPrecondition:
		return 400
	case connect.CodeUnimplemented:
		return 501
	case connect.CodeUnavailable:
		return 503
	case connect.CodeUnauthenticated:
		return 401
	}
	return 500
}
