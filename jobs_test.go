package transcodely

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// fakeJobClient is a minimal JobServiceClient stub. It embeds the generated
// interface so only the methods a test exercises need implementations; any
// other call would nil-panic, surfacing accidental use. It records the request
// message it received and returns a canned response.
type fakeJobClient struct {
	transcodelyv1connect.JobServiceClient

	gotCreate *v1.CreateJobRequest
	created   *v1.CreateJobResponse
}

func (f *fakeJobClient) Create(_ context.Context, req *connect.Request[v1.CreateJobRequest]) (*connect.Response[v1.CreateJobResponse], error) {
	f.gotCreate = req.Msg
	return connect.NewResponse(f.created), nil
}

// A Create carrying a Clip forwards start/end seconds verbatim, and the job's
// echoed clip is returned unwrapped.
func TestJobs_Create_ClipPassthrough(t *testing.T) {
	fake := &fakeJobClient{
		created: &v1.CreateJobResponse{
			Job: &v1.Job{
				Id:   "job_abc123",
				Clip: &ClipConfig{StartSeconds: 2, EndSeconds: 7},
			},
		},
	}
	j := newJobs(fake, fake, &config{})

	job, err := j.Create(context.Background(), &JobCreateParams{
		InputUrl: "https://example.com/video.mp4",
		Clip:     &ClipConfig{StartSeconds: 2, EndSeconds: 7},
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	// Request was forwarded verbatim, including the clip range.
	if fake.gotCreate.GetClip() == nil {
		t.Fatal("Create() did not forward a clip")
	}
	if got := fake.gotCreate.GetClip().GetStartSeconds(); got != 2 {
		t.Errorf("clip.start_seconds = %v, want 2", got)
	}
	if got := fake.gotCreate.GetClip().GetEndSeconds(); got != 7 {
		t.Errorf("clip.end_seconds = %v, want 7", got)
	}

	// The created job (with its echoed clip) is returned unwrapped.
	if job.GetId() != "job_abc123" {
		t.Errorf("job.id = %q, want job_abc123", job.GetId())
	}
	if got := job.GetClip().GetEndSeconds(); got != 7 {
		t.Errorf("job.clip.end_seconds = %v, want 7", got)
	}
}

// An open-ended clip (end unset = end of input) forwards start_seconds and a
// zero end_seconds.
func TestJobs_Create_ClipOpenEnded(t *testing.T) {
	fake := &fakeJobClient{created: &v1.CreateJobResponse{Job: &v1.Job{Id: "job_open"}}}
	j := newJobs(fake, fake, &config{})

	if _, err := j.Create(context.Background(), &JobCreateParams{
		InputUrl: "https://example.com/video.mp4",
		Clip:     &ClipConfig{StartSeconds: 10},
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if got := fake.gotCreate.GetClip().GetStartSeconds(); got != 10 {
		t.Errorf("clip.start_seconds = %v, want 10", got)
	}
	if got := fake.gotCreate.GetClip().GetEndSeconds(); got != 0 {
		t.Errorf("clip.end_seconds = %v, want 0 (end of input)", got)
	}
}

// Create guards nil params and still forwards a request.
func TestJobs_Create_NilParams(t *testing.T) {
	fake := &fakeJobClient{created: &v1.CreateJobResponse{Job: &v1.Job{}}}
	j := newJobs(fake, fake, &config{})

	if _, err := j.Create(context.Background(), nil); err != nil {
		t.Fatalf("Create(nil) error = %v", err)
	}
	if fake.gotCreate == nil {
		t.Error("Create(nil) did not forward a request")
	}
	if fake.gotCreate.GetClip() != nil {
		t.Error("Create(nil) should not set a clip")
	}
}

// fakeJobListClient answers List from a cursor-keyed table of pages and
// records the cursor every request carried.
type fakeJobListClient struct {
	transcodelyv1connect.JobServiceClient

	pages      map[string]*v1.ListJobsResponse
	gotCursors []string
	gotLimits  []int32
}

func (f *fakeJobListClient) List(_ context.Context, req *connect.Request[v1.ListJobsRequest]) (*connect.Response[v1.ListJobsResponse], error) {
	cursor := req.Msg.GetPagination().GetCursor()
	f.gotCursors = append(f.gotCursors, cursor)
	f.gotLimits = append(f.gotLimits, req.Msg.GetPagination().GetLimit())
	page, ok := f.pages[cursor]
	if !ok {
		return connect.NewResponse(&v1.ListJobsResponse{}), nil
	}
	return connect.NewResponse(page), nil
}

func jobPage(next string, ids ...string) *v1.ListJobsResponse {
	resp := &v1.ListJobsResponse{Pagination: &PaginationResponse{NextCursor: next}}
	for _, id := range ids {
		resp.Jobs = append(resp.Jobs, &v1.Job{Id: id})
	}
	return resp
}

// A caller-supplied starting cursor is sent on the first request, and every
// later request carries the server's opaque next_cursor verbatim. Iteration
// stops on an empty next_cursor (transcodely-go #92).
func TestJobs_List_HonoursCallerCursorThenServerCursor(t *testing.T) {
	fake := &fakeJobListClient{pages: map[string]*v1.ListJobsResponse{
		"saved_cursor":    jobPage("opaque:Zm9vYmFy", "job_3", "job_4"),
		"opaque:Zm9vYmFy": jobPage("", "job_5"),
	}}
	j := newJobs(fake, fake, &config{})

	it := j.List(context.Background(), &JobListParams{
		Pagination: &PaginationRequest{Cursor: "saved_cursor", Limit: 2},
	})
	var got []string
	for it.Next() {
		got = append(got, it.Current().GetId())
	}
	if err := it.Err(); err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if want := []string{"job_3", "job_4", "job_5"}; !equalStrings(got, want) {
		t.Errorf("jobs = %v, want %v", got, want)
	}
	if want := []string{"saved_cursor", "opaque:Zm9vYmFy"}; !equalStrings(fake.gotCursors, want) {
		t.Errorf("request cursors = %v, want %v", fake.gotCursors, want)
	}
	for i, l := range fake.gotLimits {
		if l != 2 {
			t.Errorf("request %d limit = %d, want 2", i, l)
		}
	}
}

// Without a caller cursor the first request carries none, and the iterator
// follows next_cursor until the server returns an empty one.
func TestJobs_List_FollowsNextCursorFromTheStart(t *testing.T) {
	fake := &fakeJobListClient{pages: map[string]*v1.ListJobsResponse{
		"":   jobPage("c2", "job_1"),
		"c2": jobPage("", "job_2"),
	}}
	j := newJobs(fake, fake, &config{})

	it := j.List(context.Background(), nil)
	var got []string
	for it.Next() {
		got = append(got, it.Current().GetId())
	}
	if err := it.Err(); err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if want := []string{"job_1", "job_2"}; !equalStrings(got, want) {
		t.Errorf("jobs = %v, want %v", got, want)
	}
	if want := []string{"", "c2"}; !equalStrings(fake.gotCursors, want) {
		t.Errorf("request cursors = %v, want %v", fake.gotCursors, want)
	}
}

type fakePresetListClient struct {
	transcodelyv1connect.PresetServiceClient
	gotCursors []string
}

func (f *fakePresetListClient) List(_ context.Context, req *connect.Request[v1.ListPresetsRequest]) (*connect.Response[v1.ListPresetsResponse], error) {
	f.gotCursors = append(f.gotCursors, req.Msg.GetPagination().GetCursor())
	if len(f.gotCursors) == 1 {
		return connect.NewResponse(&v1.ListPresetsResponse{
			Presets:    []*v1.Preset{{Id: "pst_1"}},
			Pagination: &PaginationResponse{NextCursor: "next"},
		}), nil
	}
	return connect.NewResponse(&v1.ListPresetsResponse{Presets: []*v1.Preset{{Id: "pst_2"}}}), nil
}

// The same starting-cursor rule holds for the other cursor-paginated lists.
func TestPresets_List_HonoursCallerCursor(t *testing.T) {
	fake := &fakePresetListClient{}
	it := newPresets(fake).List(context.Background(), &PresetListParams{
		Pagination: &PaginationRequest{Cursor: "saved"},
	})
	n := 0
	for it.Next() {
		n++
	}
	if err := it.Err(); err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if n != 2 {
		t.Errorf("presets = %d, want 2", n)
	}
	if want := []string{"saved", "next"}; !equalStrings(fake.gotCursors, want) {
		t.Errorf("request cursors = %v, want %v", fake.gotCursors, want)
	}
}
