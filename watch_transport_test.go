package transcodely

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// These tests drive Jobs.Watch and Videos.Watch over real connections. Every
// server speaks the Connect streaming wire format by hand, so a test can cut
// the stream at any byte.

const (
	watchProcessing = `{"job":{"id":"job_1","status":"processing"},"event":"progress"}`
	watchCompleted  = `{"job":{"id":"job_1","status":"completed"},"event":"completed"}`
)

func watchFrame(flags byte, payload string) []byte {
	b := make([]byte, 5, 5+len(payload))
	b[0] = flags
	binary.BigEndian.PutUint32(b[1:], uint32(len(payload)))
	return append(b, payload...)
}

// watchWriter writes stream frames and flushes each one.
type watchWriter struct{ w http.ResponseWriter }

func (s watchWriter) raw(b []byte) {
	_, _ = s.w.Write(b)
	_ = http.NewResponseController(s.w).Flush() // fails once the client is gone
}
func (s watchWriter) message(payload string) { s.raw(watchFrame(0, payload)) }
func (s watchWriter) end(payload string)     { s.raw(watchFrame(2, payload)) }

// newWatchClient serves conn for every connection, passing its number
// (starting at 1), and returns a client using hc plus the connection counter.
func newWatchClient(t *testing.T, hc *http.Client, retries int, conn func(n int32, s watchWriter, r *http.Request)) (*Client, *atomic.Int32) {
	t.Helper()
	var conns atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/connect+json")
		conn(conns.Add(1), watchWriter{w}, r)
	}))
	t.Cleanup(srv.Close)
	client, err := New("ak_test", WithBaseURL(srv.URL), WithHTTPClient(hc), WithMaxRetries(retries))
	if err != nil {
		t.Fatal(err)
	}
	return client, &conns
}

func testContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func drainJobWatch(s *Stream[*WatchJobResponse]) (last JobStatus, n int) {
	for s.Next() {
		last = s.Current().GetJob().GetStatus()
		n++
	}
	return last, n
}

// The HTTP client's Timeout bounds a whole response, body included. A watch
// that keeps receiving frames must outlive it, on one connection.
func TestWatch_OutlivesTheHTTPClientTimeout(t *testing.T) {
	stream := func(_ int32, s watchWriter, _ *http.Request) {
		for range 8 {
			s.message(watchProcessing)
			time.Sleep(50 * time.Millisecond)
		}
		s.message(watchCompleted)
		s.end(`{}`)
	}
	client, conns := newWatchClient(t, &http.Client{Timeout: 150 * time.Millisecond}, 0, stream)
	s := client.Jobs.Watch(testContext(t), "job_1")
	defer s.Close()
	if last, n := drainJobWatch(s); s.Err() != nil || last != JobStatusCompleted || n != 9 {
		t.Errorf("last = %v after %d events, Err() = %v; want completed after 9, nil", last, n, s.Err())
	}
	if got := conns.Load(); got != 1 {
		t.Errorf("connections = %d, want 1", got)
	}
}

func TestVideoWatch_OutlivesTheHTTPClientTimeout(t *testing.T) {
	client, conns := newWatchClient(t, &http.Client{Timeout: 150 * time.Millisecond}, 0, func(_ int32, s watchWriter, _ *http.Request) {
		for range 8 {
			s.message(`{"video":{"id":"vid_1","status":"processing"}}`)
			time.Sleep(50 * time.Millisecond)
		}
		s.end(`{}`)
	})
	s := client.Videos.Watch(testContext(t), "vid_1")
	defer s.Close()
	n := 0
	for s.Next() {
		n++
	}
	if s.Err() != nil || n != 8 || conns.Load() != 1 {
		t.Errorf("events = %d, connections = %d, Err() = %v; want 8, 1, nil", n, conns.Load(), s.Err())
	}
}

// Ordinary calls keep the client's Timeout.
func TestWatch_UnaryCallsKeepTheHTTPClientTimeout(t *testing.T) {
	client, _ := newWatchClient(t, &http.Client{Timeout: 100 * time.Millisecond}, 0, func(_ int32, _ watchWriter, r *http.Request) {
		<-r.Context().Done()
	})
	_, err := client.Jobs.Get(testContext(t), "job_1")
	var conn *APIConnectionError
	if !errors.As(err, &conn) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %T %v, want *APIConnectionError wrapping DeadlineExceeded", err, err)
	}
}

// A server that never answers is still bounded by the client's Timeout.
func TestWatch_NoAnswerIsBoundedByTheHTTPClientTimeout(t *testing.T) {
	client, _ := newWatchClient(t, &http.Client{Timeout: 100 * time.Millisecond}, 0, func(_ int32, _ watchWriter, r *http.Request) {
		<-r.Context().Done()
	})
	start := time.Now()
	s := client.Jobs.Watch(testContext(t), "job_1")
	defer s.Close()
	if s.Next() {
		t.Fatal("Next() = true, want false")
	}
	var conn *APIConnectionError
	if !errors.As(s.Err(), &conn) || !errors.Is(s.Err(), context.DeadlineExceeded) {
		t.Errorf("Err() = %T %v, want *APIConnectionError wrapping DeadlineExceeded", s.Err(), s.Err())
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("gave up after %s, want about 100ms", took)
	}
}

// A connection that opens and then goes silent is dropped and reopened, so a
// dead peer cannot hang the watch.
func TestWatch_SilentConnectionReconnects(t *testing.T) {
	client, conns := newWatchClient(t, &http.Client{Timeout: 150 * time.Millisecond}, 1, func(n int32, s watchWriter, r *http.Request) {
		if n == 1 {
			s.message(watchProcessing)
			<-r.Context().Done()
			return
		}
		s.message(watchCompleted)
		s.end(`{}`)
	})
	client.cfg.minWatchIdle = 0
	s := client.Jobs.Watch(testContext(t), "job_1")
	defer s.Close()
	if last, n := drainJobWatch(s); s.Err() != nil || last != JobStatusCompleted || n != 2 {
		t.Errorf("last = %v after %d events, Err() = %v; want completed after 2, nil", last, n, s.Err())
	}
	if got := conns.Load(); got != 2 {
		t.Errorf("connections = %d, want 2", got)
	}
}

// The idle limit never drops below minWatchIdle: a short client Timeout, less
// than the server's keepalive interval, must not cut a healthy watch.
func TestWatch_ShortTimeoutDoesNotCutAQuietWatch(t *testing.T) {
	client, conns := newWatchClient(t, &http.Client{Timeout: 100 * time.Millisecond}, 0, func(_ int32, s watchWriter, _ *http.Request) {
		s.message(watchProcessing)
		time.Sleep(400 * time.Millisecond)
		s.message(watchCompleted)
		s.end(`{}`)
	})
	s := client.Jobs.Watch(testContext(t), "job_1")
	defer s.Close()
	if last, _ := drainJobWatch(s); s.Err() != nil || last != JobStatusCompleted || conns.Load() != 1 {
		t.Errorf("last = %v, connections = %d, Err() = %v; want completed, 1, nil", last, conns.Load(), s.Err())
	}
}

// Only time spent waiting for the server counts as silence, not time the
// caller spends handling an event.
func TestWatch_SlowCallerIsNotIdle(t *testing.T) {
	client, conns := newWatchClient(t, &http.Client{Timeout: 150 * time.Millisecond}, 0, func(_ int32, s watchWriter, _ *http.Request) {
		s.message(watchProcessing)
		s.message(watchCompleted)
		s.end(`{}`)
	})
	client.cfg.minWatchIdle = 0
	s := client.Jobs.Watch(testContext(t), "job_1")
	defer s.Close()
	if !s.Next() {
		t.Fatalf("Next() = false: %v", s.Err())
	}
	time.Sleep(400 * time.Millisecond)
	if last, _ := drainJobWatch(s); s.Err() != nil || last != JobStatusCompleted || conns.Load() != 1 {
		t.Errorf("last = %v, connections = %d, Err() = %v; want completed, 1, nil", last, conns.Load(), s.Err())
	}
}

// A connection lost mid-stream reconnects however it was cut.
func TestWatch_DroppedConnectionReconnects(t *testing.T) {
	message := watchFrame(0, watchProcessing)
	for _, tc := range []struct {
		name string
		drop func(s watchWriter)
	}{
		{"aborted between frames", func(watchWriter) { panic(http.ErrAbortHandler) }},
		{"aborted inside a frame prefix", func(s watchWriter) { s.raw(message[:3]); panic(http.ErrAbortHandler) }},
		{"aborted inside a message", func(s watchWriter) { s.raw(message[:20]); panic(http.ErrAbortHandler) }},
		{"ended without the end-of-stream frame", func(watchWriter) {}},
		{"ended inside a frame prefix", func(s watchWriter) { s.raw(message[:3]) }},
		{"ended inside a message", func(s watchWriter) { s.raw(message[:20]) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, conns := newWatchClient(t, &http.Client{}, 1, func(n int32, s watchWriter, _ *http.Request) {
				if n == 1 {
					s.message(watchProcessing)
					tc.drop(s)
					return
				}
				s.message(watchCompleted)
				s.end(`{}`)
			})
			s := client.Jobs.Watch(testContext(t), "job_1")
			defer s.Close()
			if last, n := drainJobWatch(s); s.Err() != nil || last != JobStatusCompleted || n != 2 {
				t.Errorf("last = %v after %d events, Err() = %T %v; want completed after 2, nil", last, n, s.Err(), s.Err())
			}
			if got := conns.Load(); got != 2 {
				t.Errorf("connections = %d, want 2", got)
			}
		})
	}
}

// With no retries left, a dropped connection is an *APIConnectionError.
func TestWatch_DroppedConnectionIsAConnectionError(t *testing.T) {
	client, _ := newWatchClient(t, &http.Client{}, 0, func(_ int32, s watchWriter, _ *http.Request) {
		s.message(watchProcessing)
		panic(http.ErrAbortHandler)
	})
	s := client.Jobs.Watch(testContext(t), "job_1")
	defer s.Close()
	drainJobWatch(s)
	var conn *APIConnectionError
	if !errors.As(s.Err(), &conn) {
		t.Errorf("Err() = %T %v, want *APIConnectionError", s.Err(), s.Err())
	}
}

// Errors the server sent, and messages this SDK cannot decode, are final:
// reconnecting would only repeat them.
func TestWatch_ServerAndDecodingErrorsDoNotReconnect(t *testing.T) {
	isAPIError := func(err error) bool { var e *APIError; return errors.As(err, &e) }
	isInvalid := func(err error) bool { var e *InvalidRequestError; return errors.As(err, &e) }
	for _, tc := range []struct {
		name   string
		finish func(s watchWriter)
		check  func(error) bool
	}{
		{"server internal error", func(s watchWriter) { s.end(`{"error":{"code":"internal","message":"boom"}}`) }, isAPIError},
		{"server invalid argument", func(s watchWriter) { s.end(`{"error":{"code":"invalid_argument","message":"bad"}}`) }, isInvalid},
		{"undecodable message", func(s watchWriter) { s.message(`not json`); s.end(`{}`) }, isInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, conns := newWatchClient(t, &http.Client{}, 3, func(_ int32, s watchWriter, _ *http.Request) {
				s.message(watchProcessing)
				tc.finish(s)
			})
			s := client.Jobs.Watch(testContext(t), "job_1")
			defer s.Close()
			drainJobWatch(s)
			if !tc.check(s.Err()) {
				t.Errorf("Err() = %T %v", s.Err(), s.Err())
			}
			if got := conns.Load(); got != 1 {
				t.Errorf("connections = %d, want 1", got)
			}
		})
	}
}

// Canceling the caller's context ends the watch without a reconnect.
func TestWatch_CanceledContextDoesNotReconnect(t *testing.T) {
	client, conns := newWatchClient(t, &http.Client{Timeout: 10 * time.Second}, 3, func(_ int32, s watchWriter, r *http.Request) {
		s.message(watchProcessing)
		<-r.Context().Done()
	})
	ctx, cancel := context.WithCancel(testContext(t))
	s := client.Jobs.Watch(ctx, "job_1")
	defer s.Close()
	if !s.Next() {
		t.Fatalf("Next() = false: %v", s.Err())
	}
	time.AfterFunc(50*time.Millisecond, cancel)
	if s.Next() {
		t.Error("Next() = true after cancel, want false")
	}
	if !errors.Is(s.Err(), context.Canceled) {
		t.Errorf("Err() = %T %v, want it to wrap context.Canceled", s.Err(), s.Err())
	}
	if got := conns.Load(); got != 1 {
		t.Errorf("connections = %d, want 1", got)
	}
}
