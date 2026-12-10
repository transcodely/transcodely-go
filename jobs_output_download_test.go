package transcodely

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// fakeOutputDownloadClient stubs JobService.GetOutputDownloadUrl and records
// the request it received.
type fakeOutputDownloadClient struct {
	transcodelyv1connect.JobServiceClient

	got  *v1.GetOutputDownloadUrlRequest
	resp *v1.GetOutputDownloadUrlResponse
	err  error
}

func (f *fakeOutputDownloadClient) GetOutputDownloadUrl(_ context.Context, req *connect.Request[v1.GetOutputDownloadUrlRequest]) (*connect.Response[v1.GetOutputDownloadUrlResponse], error) {
	f.got = req.Msg
	if f.err != nil {
		return nil, f.err
	}
	return connect.NewResponse(f.resp), nil
}

func TestJobs_GetOutputDownloadUrl_RequestAndPassthrough(t *testing.T) {
	expires := time.Date(2026, 12, 10, 13, 0, 0, 0, time.UTC)
	fake := &fakeOutputDownloadClient{
		resp: &v1.GetOutputDownloadUrlResponse{
			DownloadUrl: "https://storage.example/out.mp4?sig=x",
			ExpiresAt:   timestamppb.New(expires),
			SizeBytes:   proto.Int64(2048),
			ContentType: "video/mp4",
			Filename:    "out.mp4",
		},
	}
	j := newJobs(fake, fake, &config{})

	dl, err := j.GetOutputDownloadUrl(context.Background(), "job_abc", "out_def")
	if err != nil {
		t.Fatalf("GetOutputDownloadUrl() error = %v", err)
	}
	if fake.got.GetJobId() != "job_abc" || fake.got.GetOutputId() != "out_def" {
		t.Errorf("request = %v, want job_abc/out_def", fake.got)
	}
	if dl.GetDownloadUrl() != "https://storage.example/out.mp4?sig=x" || !dl.GetExpiresAt().AsTime().Equal(expires) {
		t.Errorf("url/expiry = %q/%v", dl.GetDownloadUrl(), dl.GetExpiresAt().AsTime())
	}
	if dl.GetSizeBytes() != 2048 || dl.GetContentType() != "video/mp4" || dl.GetFilename() != "out.mp4" {
		t.Errorf("size/type/filename = %d/%q/%q", dl.GetSizeBytes(), dl.GetContentType(), dl.GetFilename())
	}
}

// Each refusal is failed_precondition carrying its own error code, surfaced
// as *PreconditionError with ErrorCode() set.
func TestJobs_GetOutputDownloadUrl_RefusalsArePreconditionErrors(t *testing.T) {
	for _, code := range []string{"output_not_completed", "output_not_single_file", "output_not_managed", "output_deleted"} {
		t.Run(code, func(t *testing.T) {
			cerr := connect.NewError(connect.CodeFailedPrecondition, errors.New("refused"))
			detail, err := connect.NewErrorDetail(&v1.ErrorDetails{Code: code, Message: "refused"})
			if err != nil {
				t.Fatal(err)
			}
			cerr.AddDetail(detail)
			j := newJobs(&fakeOutputDownloadClient{err: cerr}, nil, &config{})

			_, err = j.GetOutputDownloadUrl(context.Background(), "job_abc", "out_def")
			var pre *PreconditionError
			if !errors.As(err, &pre) {
				t.Fatalf("error = %T %v, want *PreconditionError", err, err)
			}
			if pre.ErrorCode() != code {
				t.Errorf("ErrorCode() = %q, want %q", pre.ErrorCode(), code)
			}
		})
	}
}
