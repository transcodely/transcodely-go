package transcodely

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// fakeVideoGetClient answers Get from a script of statuses; the last entry
// repeats.
type fakeVideoGetClient struct {
	transcodelyv1connect.VideoServiceClient
	mu       sync.Mutex
	statuses []string
	errMsg   string
	err      error
	gets     int
	times    []time.Time
	// block, when set, makes every read hang until its context ends (or
	// block passes, as a guard against a test hanging forever).
	block time.Duration
}

func (f *fakeVideoGetClient) Get(ctx context.Context, req *connect.Request[v1.GetVideoRequest]) (*connect.Response[v1.GetVideoResponse], error) {
	if f.block > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(f.block):
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	f.times = append(f.times, time.Now())
	if f.err != nil {
		return nil, f.err
	}
	status := f.statuses[min(f.gets-1, len(f.statuses)-1)]
	video := &v1.Video{Id: req.Msg.GetId(), Status: status, PlaybackUrl: proto.String("https://play.test/" + req.Msg.GetId())}
	if f.errMsg != "" {
		video.ErrorMessage = proto.String(f.errMsg)
	}
	return connect.NewResponse(&v1.GetVideoResponse{Video: video}), nil
}

func waitVideos(f *fakeVideoGetClient) *Videos { return newVideos(f, f, &config{}) }

// Timeout bounds every wait, so a status the helper fails to recognise as
// final fails the test in seconds instead of hanging to go test's limit.
var fastWait = &WaitOptions{PollInterval: time.Millisecond, Timeout: 5 * time.Second}

func TestWaitUntilReady_ReturnsTheReadyVideo(t *testing.T) {
	f := &fakeVideoGetClient{statuses: []string{"processing", "processing", "ready"}}
	video, err := waitVideos(f).WaitUntilReady(context.Background(), "vid_1", fastWait)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if video.GetStatus() != "ready" || video.GetPlaybackUrl() == "" || f.gets != 3 {
		t.Errorf("video = %v after %d reads", video, f.gets)
	}
}

func TestWaitUntilReady_FailedStatuses(t *testing.T) {
	for _, tc := range []struct {
		status, errMsg, want string
	}{
		{"error", "input has no video stream", "input has no video stream"},
		{"error", "", "no reason was given"},
		{"archived", "", "archived and will not become ready"},
		{"deleted", "", "deleted and will not become ready"},
		{"uploaded", "", "uploaded with processing none and will not become ready"},
	} {
		t.Run(tc.status+tc.errMsg, func(t *testing.T) {
			f := &fakeVideoGetClient{statuses: []string{"processing", tc.status}, errMsg: tc.errMsg}
			_, err := waitVideos(f).WaitUntilReady(context.Background(), "vid_1", fastWait)
			var failed *VideoFailedError
			if !errors.As(err, &failed) {
				t.Fatalf("err = %v, want *VideoFailedError", err)
			}
			if failed.Status != tc.status || failed.Video.GetId() != "vid_1" || failed.ErrorCode() != "video_failed" {
				t.Errorf("failed = %+v", failed)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("message %q does not contain %q", err.Error(), tc.want)
			}
			var sdkErr Error
			if !errors.As(err, &sdkErr) {
				t.Error("VideoFailedError does not implement Error")
			}
		})
	}
}

func TestWaitUntilReady_Timeout(t *testing.T) {
	f := &fakeVideoGetClient{statuses: []string{"processing"}}
	start := time.Now()
	_, err := waitVideos(f).WaitUntilReady(context.Background(), "vid_1",
		&WaitOptions{Timeout: 30 * time.Millisecond, PollInterval: 5 * time.Millisecond})
	var timeout *WaitTimeoutError
	if !errors.As(err, &timeout) {
		t.Fatalf("err = %v, want *WaitTimeoutError", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) || timeout.ErrorCode() != "wait_timeout" {
		t.Errorf("err = %v", err)
	}
	if timeout.Video.GetStatus() != "processing" {
		t.Errorf("last video = %v", timeout.Video)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("took %s", elapsed)
	}
}

func TestWaitUntilReady_ContextCancelIsPrompt(t *testing.T) {
	f := &fakeVideoGetClient{statuses: []string{"processing"}}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, cancel)
	start := time.Now()
	_, err := waitVideos(f).WaitUntilReady(ctx, "vid_1", &WaitOptions{PollInterval: time.Hour})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("took %s after cancel", elapsed)
	}
}

func TestWaitUntilReady_ReadErrorIsReturned(t *testing.T) {
	f := &fakeVideoGetClient{err: connect.NewError(connect.CodeNotFound, errors.New("video not found"))}
	_, err := waitVideos(f).WaitUntilReady(context.Background(), "vid_missing", fastWait)
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("err = %v, want *NotFoundError", err)
	}
}

func TestWaitUntilReady_RejectsNegativeOptions(t *testing.T) {
	f := &fakeVideoGetClient{statuses: []string{"ready"}}
	for _, opts := range []*WaitOptions{{Timeout: -1}, {PollInterval: -1}} {
		if _, err := waitVideos(f).WaitUntilReady(context.Background(), "vid_1", opts); err == nil {
			t.Errorf("opts %+v accepted", opts)
		}
	}
	if f.gets != 0 {
		t.Errorf("reads = %d, want 0", f.gets)
	}
}

// A very short PollInterval is raised to the floor, so a typo cannot turn the
// wait into a busy loop against the API.
func TestWaitUntilReady_PollIntervalHasAFloor(t *testing.T) {
	f := &fakeVideoGetClient{statuses: []string{"processing", "ready"}}
	if _, err := waitVideos(f).WaitUntilReady(context.Background(), "vid_1", &WaitOptions{PollInterval: time.Nanosecond}); err != nil {
		t.Fatalf("err = %v", err)
	}
	if gap := f.times[1].Sub(f.times[0]); gap < MinWaitPollInterval-10*time.Millisecond {
		t.Errorf("reads %s apart, want at least %s", gap, MinWaitPollInterval)
	}
}

// A slow read cannot run past Timeout: each read is bounded by the time left.
func TestWaitUntilReady_SlowReadIsBoundedByTimeout(t *testing.T) {
	f := &fakeVideoGetClient{statuses: []string{"processing"}, block: 5 * time.Second}
	start := time.Now()
	_, err := waitVideos(f).WaitUntilReady(context.Background(), "vid_1", &WaitOptions{Timeout: 50 * time.Millisecond})
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("took %s with a 50ms timeout", elapsed)
	}
	var timeout *WaitTimeoutError
	if !errors.As(err, &timeout) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want *WaitTimeoutError", err)
	}
}
