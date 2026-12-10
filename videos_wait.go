package transcodely

import (
	"context"
	"fmt"
	"time"
)

// DefaultWaitPollInterval is how often [Videos.WaitUntilReady] reads the
// video when WaitOptions.PollInterval is 0.
const DefaultWaitPollInterval = 2 * time.Second

// MinWaitPollInterval is the shortest PollInterval [Videos.WaitUntilReady]
// uses; a shorter one is raised to it.
const MinWaitPollInterval = 500 * time.Millisecond

// WaitOptions configures [Videos.WaitUntilReady]. The zero value polls every
// 2 seconds for as long as ctx allows.
type WaitOptions struct {
	// Timeout gives up after this long with a *WaitTimeoutError. 0 means no
	// limit beyond ctx's own deadline.
	Timeout time.Duration
	// PollInterval is the time between two reads. 0 means 2 seconds; less
	// than 500 ms is raised to 500 ms.
	PollInterval time.Duration
}

// VideoFailedError is returned by [Videos.WaitUntilReady] when the video
// reached a status it will never leave for ready: "error" (the message
// carries the video's error_message), "archived", "deleted" or "uploaded"
// (created with UploadProcessingNone, so nothing is encoded). Video is the
// last snapshot read and Status its status. ErrorCode() is "video_failed".
type VideoFailedError struct {
	baseError
	Video  *Video
	Status string
}

// WaitTimeoutError is returned by [Videos.WaitUntilReady] when
// WaitOptions.Timeout passed while the video was still processing. Nothing is
// canceled; call again to keep waiting. Video is the last snapshot read.
// ErrorCode() is "wait_timeout", and errors.Is(err, context.DeadlineExceeded)
// holds.
type WaitTimeoutError struct {
	baseError
	Video *Video
}

// WaitUntilReady blocks until the video is ready and returns it, carrying
// PlaybackUrl, EmbedUrl and the rest of the playback surface. It reads the
// video every opts.PollInterval (nil opts uses the defaults), and bounds each
// read by the time left before opts.Timeout.
//
// Call it after the upload has completed ([Uploads.PutFile] returns then). A
// video still uploading is waiting for its bytes, not processing, so waiting
// on it runs until the timeout or ctx ends.
//
// It returns a *VideoFailedError when the video is in error, archived,
// deleted or uploaded (an upload with UploadProcessingNone is never encoded), a *WaitTimeoutError when opts.Timeout passes, ctx.Err() when ctx
// ends first, and the read's own error (for example a *NotFoundError) when a
// read fails after the client's retries.
func (v *Videos) WaitUntilReady(ctx context.Context, id string, opts *WaitOptions) (*Video, error) {
	if opts == nil {
		opts = &WaitOptions{}
	}
	if opts.Timeout < 0 {
		return nil, fmt.Errorf("transcodely: Timeout must be 0 or more, got %s", opts.Timeout)
	}
	if opts.PollInterval < 0 {
		return nil, fmt.Errorf("transcodely: PollInterval must be 0 or more, got %s", opts.PollInterval)
	}
	interval := opts.PollInterval
	if interval == 0 {
		interval = DefaultWaitPollInterval
	}
	interval = max(interval, MinWaitPollInterval)

	// readCtx bounds every read by the timeout, so a slow read cannot run
	// past it; ctx stays the caller's own.
	readCtx := ctx
	var deadline time.Time
	if opts.Timeout > 0 {
		deadline = time.Now().Add(opts.Timeout)
		var cancel context.CancelFunc
		readCtx, cancel = context.WithDeadline(ctx, deadline)
		defer cancel()
	}
	var video *Video
	timedOut := func() error {
		status := video.GetStatus()
		if status == "" {
			status = "not ready"
		}
		return &WaitTimeoutError{
			baseError: baseError{
				code:  "wait_timeout",
				msg:   fmt.Sprintf("video %s was still %s after %s", id, status, opts.Timeout),
				cause: context.DeadlineExceeded,
			},
			Video: video,
		}
	}

	for {
		got, err := v.Get(readCtx, id)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return nil, ctxErr
			}
			if readCtx.Err() != nil {
				return nil, timedOut()
			}
			return nil, err
		}
		video = got
		status := video.GetStatus()
		switch status {
		case "ready":
			return video, nil
		case "error":
			reason := video.GetErrorMessage()
			if reason == "" {
				reason = "no reason was given"
			}
			return nil, &VideoFailedError{
				baseError: baseError{code: "video_failed", msg: fmt.Sprintf("video %s failed to process: %s", id, reason)},
				Video:     video,
				Status:    status,
			}
		case "uploaded":
			return nil, &VideoFailedError{
				baseError: baseError{code: "video_failed", msg: fmt.Sprintf("video %s was uploaded with processing none and will not become ready", id)},
				Video:     video,
				Status:    status,
			}
		case "archived", "deleted":
			return nil, &VideoFailedError{
				baseError: baseError{code: "video_failed", msg: fmt.Sprintf("video %s is %s and will not become ready", id, status)},
				Video:     video,
				Status:    status,
			}
		}

		delay := interval
		if !deadline.IsZero() {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				return nil, timedOut()
			}
			delay = min(delay, remaining)
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}
