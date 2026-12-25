package transcodely

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"connectrpc.com/connect"
)

// defaultMinWatchIdle is ten times the API's 3-second keepalive interval.
const defaultMinWatchIdle = 30 * time.Second

// watchHTTPClient sends the Watch RPCs. It uses the configured *http.Client
// with one difference: http.Client.Timeout covers reading the whole response
// body, which would cut every watch that runs longer, so here the Timeout
// bounds silence instead of the total duration:
//
//   - waiting for the response headers, by exactly Timeout;
//   - waiting for more data on an open stream, by Timeout or minWatchIdle,
//     whichever is longer (the API sends something every 3 seconds, so a short
//     Timeout must not cut a quiet but healthy watch).
//
// A Timeout of 0 sets no limit, as it does for ordinary calls.
//
// It also reports a connection lost mid-stream as unavailable. connect-go
// itself labels a cut stream invalid_argument, internal or unknown depending
// on the byte it was cut at, which cannot be told apart from an error the
// server sent.
type watchHTTPClient struct {
	cfg *config
}

func (c watchHTTPClient) Do(req *http.Request) (*http.Response, error) {
	client := *c.cfg.httpClient
	timeout := client.Timeout
	client.Timeout = 0

	ctx, cancel := context.WithCancel(req.Context())
	body := &watchBody{ctx: req.Context(), cancel: cancel}
	stop := body.limitWait(timeout)
	resp, err := client.Do(req.WithContext(ctx))
	stop()
	if err != nil {
		cancel()
		if body.expired.Load() {
			return nil, fmt.Errorf("no response within %s: %w", timeout, context.DeadlineExceeded)
		}
		return nil, err
	}
	if timeout > 0 {
		body.idle = max(timeout, c.cfg.minWatchIdle)
	}
	body.ReadCloser = resp.Body
	resp.Body = body
	return resp, nil
}

// watchBody is the response body of a Watch RPC.
type watchBody struct {
	io.ReadCloser
	ctx     context.Context // the caller's
	cancel  context.CancelFunc
	idle    time.Duration
	expired atomic.Bool
	frames  frameTracker
}

// limitWait aborts the request unless the returned func is called within d.
func (b *watchBody) limitWait(d time.Duration) (stop func()) {
	if d <= 0 {
		return func() {}
	}
	timer := time.AfterFunc(d, func() {
		b.expired.Store(true)
		b.cancel()
	})
	return func() { timer.Stop() }
}

func (b *watchBody) Read(p []byte) (int, error) {
	stop := b.limitWait(b.idle)
	n, err := b.ReadCloser.Read(p)
	stop()
	b.frames.advance(p[:n])
	switch {
	case err == nil:
		return n, nil
	case b.ctx.Err() != nil:
		// The caller canceled, or its deadline passed.
		return n, err
	case b.expired.Load():
		return n, fmt.Errorf("watch connection silent for too long: %w", context.DeadlineExceeded)
	case errors.Is(err, io.EOF):
		if b.frames.complete() {
			return n, err
		}
		err = io.ErrUnexpectedEOF
	}
	return n, connect.NewError(connect.CodeUnavailable, fmt.Errorf("watch connection lost: %w", err))
}

func (b *watchBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}

// frameTracker follows the Connect streaming framing (1 flag byte, a 4-byte
// big-endian length, the payload) far enough to know whether the server
// finished the stream: a complete frame carrying the end-of-stream flag.
type frameTracker struct {
	prefix    [5]byte
	prefixLen int
	remaining uint32 // payload bytes still to come
	ended     bool
}

const frameFlagEndStream = 0b10

func (f *frameTracker) advance(p []byte) {
	for len(p) > 0 {
		if f.prefixLen < len(f.prefix) {
			n := copy(f.prefix[f.prefixLen:], p)
			f.prefixLen += n
			p = p[n:]
			if f.prefixLen < len(f.prefix) {
				return
			}
			f.remaining = binary.BigEndian.Uint32(f.prefix[1:])
		} else {
			n := min(uint64(f.remaining), uint64(len(p)))
			f.remaining -= uint32(n)
			p = p[n:]
		}
		if f.remaining == 0 {
			f.ended = f.prefix[0]&frameFlagEndStream != 0
			f.prefixLen = 0
		}
	}
}

func (f *frameTracker) complete() bool { return f.ended && f.prefixLen == 0 }
