package transcodely

import (
	"context"
	"errors"
	"math/rand"
	"net/http"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// authInterceptor injects Authorization, User-Agent, and the calendar API
// version header on every outgoing request. It also captures X-Request-Id
// from responses so downstream interceptors and error helpers can surface it.
func authInterceptor(cfg *config) connect.Interceptor {
	return connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			setStandardHeaders(req.Header(), cfg)
			return next(ctx, req)
		}
	})
}

// setStandardHeaders applies the headers every RPC carries. Kept in one place
// so unary and streaming wiring cannot drift apart.
func setStandardHeaders(h http.Header, cfg *config) {
	h.Set("Authorization", "Bearer "+cfg.apiKey)
	h.Set("User-Agent", cfg.userAgent)
	h.Set("Transcodely-Version", cfg.apiVersion)
	if cfg.orgID != "" {
		h.Set("X-Organization-ID", cfg.orgID)
	}
}

// streamingAuthInterceptor mirrors authInterceptor for server-streaming RPCs
// (Watch). Unary and streaming clients each need their own interceptor wiring.
func streamingAuthInterceptor(cfg *config) connect.Interceptor {
	return interceptorFunc{
		unary: func(next connect.UnaryFunc) connect.UnaryFunc {
			return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
				setStandardHeaders(req.Header(), cfg)
				return next(ctx, req)
			}
		},
		streamingClient: func(next connect.StreamingClientFunc) connect.StreamingClientFunc {
			return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
				conn := next(ctx, spec)
				setStandardHeaders(conn.RequestHeader(), cfg)
				return conn
			}
		},
	}
}

// idempotencyInterceptor injects an Idempotency-Key header, when the caller
// did not supply one, on every call whose duplicate would do harm: each
// service's Create, and the calls listed in keyedProcedures.
// It runs outside retryInterceptor, so every retry of one call carries the
// same key and the API gates the duplicate instead of executing it twice.
// WithAutoIdempotency(false) turns it off.
func idempotencyInterceptor(cfg *config) connect.Interceptor {
	return connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if cfg.idempotency && isMutating(req.Spec().Procedure) && req.Header().Get("Idempotency-Key") == "" {
				req.Header().Set("Idempotency-Key", uuid.New().String())
			}
			return next(ctx, req)
		}
	})
}

// keyedProcedures are the RPCs not named exactly Create that get an automatic
// Idempotency-Key. A retried CreateFromUrl would encode, and bill, the video
// twice; a retried CreateWebhookEndpoint would leave a second endpoint whose
// secret nobody received; a retried AddItems would append its items twice; and
// a retried Start, Pause or Resume whose first attempt landed would be refused
// with import_invalid_state.
//
// The list is deliberately not "every non-read RPC". The API replays the first
// response to a duplicate key from the same API key, except when that response
// carried a secret or a signed URL: then it answers already_exists ("re-fetch
// the resource"). For a call that is naturally idempotent (an Update, a Cancel
// of a specific ID), or whose duplicate is harmless (CreateUpload leaves an
// empty upload), an unkeyed retry after a lost response returns a usable
// result, while a keyed one could return that conflict.
var keyedProcedures = map[string]bool{
	transcodelyv1connect.VideoServiceCreateFromUrlProcedure:           true,
	transcodelyv1connect.WebhookServiceCreateWebhookEndpointProcedure: true,
	transcodelyv1connect.ImportServiceAddItemsProcedure:               true,
	transcodelyv1connect.ImportServiceStartProcedure:                  true,
	transcodelyv1connect.ImportServicePauseProcedure:                  true,
	transcodelyv1connect.ImportServiceResumeProcedure:                 true,
}

// retryInterceptor retries transient failures with exponential backoff and
// full jitter. Every unary RPC is retried, with or without an Idempotency-Key,
// so an RPC whose duplicate would do harm must be matched by isMutating.
func retryInterceptor(cfg *config) connect.Interceptor {
	return connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if cfg.maxRetries == 0 {
				return next(ctx, req)
			}
			var lastErr error
			for attempt := 0; attempt <= cfg.maxRetries; attempt++ {
				resp, err := next(ctx, req)
				if err == nil {
					return resp, nil
				}
				lastErr = err
				if !isRetryable(err) {
					return nil, err
				}
				if attempt == cfg.maxRetries {
					break
				}
				delay := backoff(attempt, err)
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(delay):
				}
			}
			return nil, lastErr
		}
	})
}

func isMutating(procedure string) bool {
	// Create RPCs make a new entity per call, and keyedProcedures are the
	// state changes whose duplicate is not harmless. Update, Cancel, Confirm,
	// etc. already have a deterministic side-effect target (a specific entity
	// ID) so a duplicate request is naturally idempotent.
	return endsWith(procedure, "/Create") || keyedProcedures[procedure]
}

func endsWith(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}

func isRetryable(err error) bool {
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) {
		// Network failure (no HTTP response) — always safe to retry.
		return true
	}
	switch connectErr.Code() {
	case connect.CodeUnavailable, connect.CodeDeadlineExceeded,
		connect.CodeAborted:
		return true
	case connect.CodeResourceExhausted:
		return isRateLimitCode(wireErrorCode(connectErr))
	}
	return false
}

// isRateLimitCode reports whether a resource_exhausted (HTTP 429) answer is a
// rate limit, which clears by itself and is worth retrying, rather than a
// quota refusal such as limit_exceeded (the app's spend cap) or
// queue_limit_exceeded, which a retry cannot fix. Only the rate-limit shapes
// are listed: no code, the generic resource_exhausted fallback, and any code
// naming a rate limit. Every other code, including one this SDK has never
// seen, is treated as a quota and surfaced at once.
func isRateLimitCode(code string) bool {
	return code == "" ||
		code == connect.CodeResourceExhausted.String() ||
		strings.Contains(code, "rate_limit")
}

func backoff(attempt int, err error) time.Duration {
	// Honor server-supplied Retry-After if present.
	var connectErr *connect.Error
	if errors.As(err, &connectErr) && connectErr.Meta() != nil {
		if v := connectErr.Meta().Get("Retry-After"); v != "" {
			if secs, perr := strconv.Atoi(v); perr == nil {
				return time.Duration(secs) * time.Second
			}
		}
	}
	base := 100 * time.Millisecond
	max := 4 * time.Second
	// Capping the exponent keeps a large WithMaxRetries from overflowing.
	exp := base << min(attempt, 10)
	if exp > max {
		exp = max
	}
	jitter := time.Duration(rand.Int63n(int64(exp))) //nolint:gosec // jitter only
	return jitter
}

// interceptorFunc adapts ad-hoc functions to the connect.Interceptor interface
// when we need to override both unary and streaming handling.
type interceptorFunc struct {
	unary           func(connect.UnaryFunc) connect.UnaryFunc
	streamingClient func(connect.StreamingClientFunc) connect.StreamingClientFunc
}

func (f interceptorFunc) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	if f.unary == nil {
		return next
	}
	return f.unary(next)
}

func (f interceptorFunc) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	if f.streamingClient == nil {
		return next
	}
	return f.streamingClient(next)
}

func (f interceptorFunc) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}
