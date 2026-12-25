package transcodely

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

// Calls whose duplicate does harm carry one Idempotency-Key across the SDK's
// own retries, so a lost response cannot make the API run them twice.
func TestRetry_KeyedCreatesReuseTheIdempotencyKey(t *testing.T) {
	unavailable := wireReply{status: http.StatusServiceUnavailable, body: `{"code":"unavailable","message":"try again"}`, headers: map[string]string{"Retry-After": "0"}}
	for _, tc := range []struct {
		name string
		ok   string
		call func(*Client) error
	}{
		{"Videos.CreateFromUrl", `{"video":{"id":"vid_1"}}`, func(c *Client) error {
			v, err := c.Videos.CreateFromUrl(context.Background(), &VideoCreateFromUrlParams{Url: "https://cdn.example.com/a.mp4"})
			if err == nil && v.GetId() != "vid_1" {
				return errors.New("video id lost")
			}
			return err
		}},
		{"WebhookEndpoints.Create", `{"endpoint":{"id":"whe_1"}}`, func(c *Client) error {
			_, err := c.WebhookEndpoints.Create(context.Background(), &WebhookEndpointCreateParams{Url: "https://example.com/hook"})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, ws := newWireServerWith(t, []Option{WithMaxRetries(2)}, unavailable, wireReply{body: tc.ok})
			if err := tc.call(client); err != nil {
				t.Fatal(err)
			}
			if len(ws.reqs) != 2 {
				t.Fatalf("requests = %d, want 2 (one 503, one retry)", len(ws.reqs))
			}
			first, second := ws.reqs[0].Headers.Get("Idempotency-Key"), ws.reqs[1].Headers.Get("Idempotency-Key")
			if first == "" || second != first {
				t.Errorf("Idempotency-Key = %q then %q, want one non-empty key on both attempts", first, second)
			}
		})
	}
}

// When the first attempt landed but its response was lost and the API did not
// keep it, the retry is answered with a conflict, not a second endpoint.
func TestWebhookEndpoints_Create_RetryAfterLostResponseIsAConflict(t *testing.T) {
	unavailable := wireReply{status: http.StatusServiceUnavailable, body: `{"code":"unavailable","message":"try again"}`, headers: map[string]string{"Retry-After": "0"}}
	conflict := wireReply{status: http.StatusConflict, body: `{"code":"already_exists","message":"Idempotency-Key replay: re-fetch the resource"}`}
	client, ws := newWireServerWith(t, []Option{WithMaxRetries(2)}, unavailable, conflict)
	_, err := client.WebhookEndpoints.Create(context.Background(), &WebhookEndpointCreateParams{Url: "https://example.com/hook"})
	var ce *ConflictError
	if !errors.As(err, &ce) {
		t.Fatalf("Create error = %T %v, want *ConflictError", err, err)
	}
	if len(ws.reqs) != 2 {
		t.Errorf("requests = %d, want 2 (the conflict is final)", len(ws.reqs))
	}
}
