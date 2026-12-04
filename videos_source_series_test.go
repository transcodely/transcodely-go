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

// fakeSourceSeriesClient stubs the two VideoService RPCs added in API 5.54
// and records the request each one received.
type fakeSourceSeriesClient struct {
	transcodelyv1connect.VideoServiceClient

	gotSource *v1.GetSourceDownloadUrlRequest
	source    *v1.GetSourceDownloadUrlResponse
	sourceErr error

	gotSeries *v1.GetPlaybackSeriesRequest
	series    *v1.GetPlaybackSeriesResponse
}

func (f *fakeSourceSeriesClient) GetSourceDownloadUrl(_ context.Context, req *connect.Request[v1.GetSourceDownloadUrlRequest]) (*connect.Response[v1.GetSourceDownloadUrlResponse], error) {
	f.gotSource = req.Msg
	if f.sourceErr != nil {
		return nil, f.sourceErr
	}
	return connect.NewResponse(f.source), nil
}

func (f *fakeSourceSeriesClient) GetPlaybackSeries(_ context.Context, req *connect.Request[v1.GetPlaybackSeriesRequest]) (*connect.Response[v1.GetPlaybackSeriesResponse], error) {
	f.gotSeries = req.Msg
	return connect.NewResponse(f.series), nil
}

func TestVideos_GetSourceDownloadUrl_RequestAndPassthrough(t *testing.T) {
	expires := time.Date(2026, 12, 4, 13, 0, 0, 0, time.UTC)
	fake := &fakeSourceSeriesClient{
		source: &v1.GetSourceDownloadUrlResponse{
			DownloadUrl: "https://storage.example/source.mp4?sig=x",
			ExpiresAt:   timestamppb.New(expires),
			SizeBytes:   proto.Int64(1048576),
			ContentType: proto.String("video/mp4"),
		},
	}
	v := newVideos(fake, fake, &config{})

	dl, err := v.GetSourceDownloadUrl(context.Background(), "vid_abc")
	if err != nil {
		t.Fatalf("GetSourceDownloadUrl() error = %v", err)
	}
	if got := fake.gotSource.GetVideoId(); got != "vid_abc" {
		t.Errorf("video_id = %q, want vid_abc", got)
	}
	if dl.GetDownloadUrl() != "https://storage.example/source.mp4?sig=x" {
		t.Errorf("download_url = %q", dl.GetDownloadUrl())
	}
	if !dl.GetExpiresAt().AsTime().Equal(expires) {
		t.Errorf("expires_at = %v, want %v", dl.GetExpiresAt().AsTime(), expires)
	}
	if dl.GetSizeBytes() != 1048576 || dl.GetContentType() != "video/mp4" {
		t.Errorf("size/content type = %d/%q, want 1048576/video/mp4", dl.GetSizeBytes(), dl.GetContentType())
	}
}

// No stored source (deleted by retention, never in Transcodely storage, or
// upload incomplete) is failed_precondition, surfaced as *PreconditionError.
func TestVideos_GetSourceDownloadUrl_NoSourceIsPreconditionError(t *testing.T) {
	fake := &fakeSourceSeriesClient{
		sourceErr: connect.NewError(connect.CodeFailedPrecondition, errors.New("the source file was deleted")),
	}
	v := newVideos(fake, fake, &config{})

	_, err := v.GetSourceDownloadUrl(context.Background(), "vid_gone")
	var pre *PreconditionError
	if !errors.As(err, &pre) {
		t.Fatalf("error = %T %v, want *PreconditionError", err, err)
	}
}

func TestVideos_GetPlaybackSeries_RequestAndPassthrough(t *testing.T) {
	fake := &fakeSourceSeriesClient{
		series: &v1.GetPlaybackSeriesResponse{
			Daily: []*VideoStatsDay{
				{Date: "2026-11-01", Plays: 4, WatchSeconds: 200, UniqueViewers: 3},
				{Date: "2026-11-02"},
			},
			Totals:    &VideoStatsTotals{Plays: 4, WatchSeconds: 200, UniqueViewers: 3},
			StartDate: "2026-11-01",
			EndDate:   "2026-11-02",
		},
	}
	v := newVideos(fake, fake, &config{})

	res, err := v.GetPlaybackSeries(context.Background(), &VideoGetPlaybackSeriesParams{
		AppId:     proto.String("app_123"),
		StartDate: proto.String("2026-11-01"),
		EndDate:   proto.String("2026-11-02"),
	})
	if err != nil {
		t.Fatalf("GetPlaybackSeries() error = %v", err)
	}
	if fake.gotSeries.GetAppId() != "app_123" ||
		fake.gotSeries.GetStartDate() != "2026-11-01" || fake.gotSeries.GetEndDate() != "2026-11-02" {
		t.Errorf("request = %v, want app_123 2026-11-01..2026-11-02", fake.gotSeries)
	}
	// Days without playback are kept: the series is returned as is.
	if got := len(res.GetDaily()); got != 2 {
		t.Fatalf("daily len = %d, want 2", got)
	}
	if res.GetDaily()[1].GetPlays() != 0 {
		t.Errorf("daily[1].plays = %d, want 0", res.GetDaily()[1].GetPlays())
	}
	if res.GetTotals().GetPlays() != 4 || res.GetStartDate() != "2026-11-01" || res.GetEndDate() != "2026-11-02" {
		t.Errorf("totals/window = %d %s..%s", res.GetTotals().GetPlays(), res.GetStartDate(), res.GetEndDate())
	}
}

func TestVideos_GetPlaybackSeries_NilParams(t *testing.T) {
	fake := &fakeSourceSeriesClient{series: &v1.GetPlaybackSeriesResponse{}}
	v := newVideos(fake, fake, &config{})

	if _, err := v.GetPlaybackSeries(context.Background(), nil); err != nil {
		t.Fatalf("GetPlaybackSeries(nil) error = %v", err)
	}
	if fake.gotSeries == nil {
		t.Error("GetPlaybackSeries(nil) did not forward a request")
	}
}

// fakeFilteredVideoListClient returns two pages and records every request.
type fakeFilteredVideoListClient struct {
	transcodelyv1connect.VideoServiceClient
	reqs []*v1.ListVideosRequest
}

func (f *fakeFilteredVideoListClient) List(_ context.Context, req *connect.Request[v1.ListVideosRequest]) (*connect.Response[v1.ListVideosResponse], error) {
	f.reqs = append(f.reqs, req.Msg)
	resp := &v1.ListVideosResponse{Videos: []*v1.Video{{Id: "vid_1"}}}
	if len(f.reqs) == 1 {
		resp.NextPageToken = proto.String("tok_2")
	}
	return connect.NewResponse(resp), nil
}

// A page token is only valid with the filters and order it was issued for,
// so every page must carry the caller's query, tags, visibility and order.
func TestVideos_List_KeepsFiltersAndOrderOnEveryPage(t *testing.T) {
	f := &fakeFilteredVideoListClient{}
	it := newVideos(f, f, &config{}).List(context.Background(), &VideoListParams{
		Query:      proto.String("intro"),
		Tags:       []string{"course", "2026"},
		Visibility: proto.String("public"),
		OrderBy:    VideoListOrderTitleAsc,
	})
	n := 0
	for it.Next() {
		n++
	}
	if err := it.Err(); err != nil {
		t.Fatal(err)
	}
	if n != 2 || len(f.reqs) != 2 {
		t.Fatalf("items = %d, requests = %d, want 2 and 2", n, len(f.reqs))
	}
	for i, req := range f.reqs {
		if req.GetQuery() != "intro" || len(req.GetTags()) != 2 || req.GetTags()[1] != "2026" ||
			req.GetVisibility() != "public" || req.GetOrderBy() != VideoListOrderTitleAsc {
			t.Errorf("request %d dropped a filter: %v", i, req)
		}
	}
	if f.reqs[0].PageToken != nil || f.reqs[1].GetPageToken() != "tok_2" {
		t.Errorf("page tokens = %v, %q; want none then tok_2", f.reqs[0].PageToken, f.reqs[1].GetPageToken())
	}
}
