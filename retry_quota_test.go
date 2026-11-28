package transcodely

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// resourceExhaustedThenOK answers the first request with a 429 exactly as the
// API sends a resource_exhausted refusal (Connect JSON error body, the stable
// discriminator in the `error-code` header, Retry-After 0 so a retry would not
// sleep) and every later request with 200. errorCode "" omits the header, the
// shape of a bare rate limit.
func resourceExhaustedThenOK(t *testing.T, errorCode string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			if errorCode != "" {
				w.Header().Set("Error-Code", errorCode)
			}
			w.Header().Set("Retry-After", "0")
			w.Header().Set("X-Request-Id", "req_quota")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"code":"resource_exhausted","message":"refused"}`))
			return
		}
		_, _ = w.Write([]byte(`{"job":{"id":"job_abc123def456"}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

// A quota refusal answered with 429 is not transient: retrying it only spends
// the caller's retry budget (and, on a create, re-submits work the account has
// no room for). It must reach the caller after exactly one request, as the
// SDK's RateLimitError carrying the wire code.
func TestRetry_QuotaRefusal429IsNotRetried(t *testing.T) {
	for _, code := range []string{
		"limit_exceeded",
		"queue_limit_exceeded",
		"free_trial_unavailable_today",
		// A quota code this SDK has never heard of defaults to not retried.
		"some_future_quota_exceeded",
	} {
		t.Run(code, func(t *testing.T) {
			srv, calls := resourceExhaustedThenOK(t, code)
			client, err := New("ak_test", WithBaseURL(srv.URL), WithMaxRetries(2))
			if err != nil {
				t.Fatal(err)
			}
			_, err = client.Jobs.Get(context.Background(), "job_abc123def456")
			if got := calls.Load(); got != 1 {
				t.Fatalf("requests = %d, want exactly 1 (a %s refusal must not be auto-retried)", got, code)
			}
			var rl *RateLimitError
			if !errors.As(err, &rl) {
				t.Fatalf("want *RateLimitError, got %T: %v", err, err)
			}
			if rl.ErrorCode() != code {
				t.Errorf("ErrorCode() = %q, want %q (from the error-code header)", rl.ErrorCode(), code)
			}
			if rl.HTTPStatus() != http.StatusTooManyRequests {
				t.Errorf("HTTPStatus() = %d, want 429", rl.HTTPStatus())
			}
			if rl.RequestID() != "req_quota" {
				t.Errorf("RequestID() = %q, want req_quota", rl.RequestID())
			}
		})
	}
}

// A real rate limit is still retried: a 429 with no code, the generic
// resource_exhausted fallback, and every rate-limit code the API sends.
func TestRetry_RateLimit429IsStillRetried(t *testing.T) {
	for _, code := range []string{
		"",
		"resource_exhausted",
		"watch_rate_limited",
		"webhook_test_rate_limit",
		"rate_limit_error",
		"target_rate_limited",
	} {
		name := code
		if name == "" {
			name = "no_code"
		}
		t.Run(name, func(t *testing.T) {
			srv, calls := resourceExhaustedThenOK(t, code)
			client, err := New("ak_test", WithBaseURL(srv.URL), WithMaxRetries(2))
			if err != nil {
				t.Fatal(err)
			}
			job, err := client.Jobs.Get(context.Background(), "job_abc123def456")
			if err != nil {
				t.Fatalf("want success after one retry, got %v", err)
			}
			if job.GetId() != "job_abc123def456" {
				t.Errorf("job id = %q", job.GetId())
			}
			if got := calls.Load(); got != 2 {
				t.Errorf("requests = %d, want 2 (one 429, one retry)", got)
			}
		})
	}
}
