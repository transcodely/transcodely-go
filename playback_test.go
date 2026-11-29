package transcodely

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// Every message, enum and enum value added in the api 5.52 sync is
// re-exported, and each alias is the generated type itself. These
// declarations fail to compile if an alias is missing or points elsewhere.
var (
	_ *v1.PlaybackSigningKey               = (*PlaybackSigningKey)(nil)
	_ *v1.CreatePlaybackSigningKeyRequest  = (*PlaybackSigningKeyCreateParams)(nil)
	_ *v1.CreatePlaybackSigningKeyResponse = (*PlaybackSigningKeyCreateResult)(nil)
	_ *v1.ListPlaybackSigningKeysRequest   = (*PlaybackSigningKeyListParams)(nil)
	_ *v1.ListPlaybackSigningKeysResponse  = (*PlaybackSigningKeyListResult)(nil)
	_ *v1.RotatePlaybackSigningKeyRequest  = (*PlaybackSigningKeyRotateParams)(nil)
	_ *v1.RotatePlaybackSigningKeyResponse = (*PlaybackSigningKeyRotateResult)(nil)
	_ *v1.DeletePlaybackSigningKeyRequest  = (*PlaybackSigningKeyDeleteParams)(nil)
	_ *v1.DeletePlaybackSigningKeyResponse = (*PlaybackSigningKeyDeleteResult)(nil)
	_ *v1.CreatePlaybackTokenRequest       = (*VideoCreatePlaybackTokenParams)(nil)
	_ *v1.CreatePlaybackTokenResponse      = (*VideoCreatePlaybackTokenResult)(nil)

	_ *v1.ViewerProgress                  = (*ViewerProgress)(nil)
	_ *v1.ViewerProgressSummary           = (*ViewerProgressSummary)(nil)
	_ *v1.VideoProgressSummary            = (*VideoProgressSummary)(nil)
	_ *v1.ProgressExport                  = (*ProgressExport)(nil)
	_ *v1.GetViewerProgressRequest        = (*VideoGetViewerProgressParams)(nil)
	_ *v1.GetViewerProgressResponse       = (*VideoGetViewerProgressResult)(nil)
	_ *v1.ListViewerProgressRequest       = (*VideoListViewerProgressParams)(nil)
	_ *v1.ListViewerProgressResponse      = (*VideoListViewerProgressResult)(nil)
	_ *v1.DeleteViewerDataRequest         = (*VideoDeleteViewerDataParams)(nil)
	_ *v1.DeleteViewerDataResponse        = (*VideoDeleteViewerDataResult)(nil)
	_ *v1.SummarizeViewerProgressRequest  = (*VideoSummarizeViewerProgressParams)(nil)
	_ *v1.SummarizeViewerProgressResponse = (*VideoSummarizeViewerProgressResult)(nil)
	_ *v1.CreateProgressExportRequest     = (*VideoCreateProgressExportParams)(nil)
	_ *v1.CreateProgressExportResponse    = (*VideoCreateProgressExportResult)(nil)
	_ *v1.GetProgressExportRequest        = (*VideoGetProgressExportParams)(nil)
	_ *v1.GetProgressExportResponse       = (*VideoGetProgressExportResult)(nil)

	_ *v1.VideoTruncation    = (*VideoTruncation)(nil)
	_ *v1.AppEffectiveLimits = (*AppEffectiveLimits)(nil)
	_ *v1.GetAppRequest      = (*AppGetParams)(nil)
	_ *v1.GetAppResponse     = (*AppGetResult)(nil)

	_ *v1.VimeoImportSource                     = (*VimeoImportSource)(nil)
	_ *v1.ImportSourceFile                      = (*ImportSourceFile)(nil)
	_ *v1.ImportPreview                         = (*ImportPreview)(nil)
	_ *v1.ImportSourceAccount                   = (*ImportSourceAccount)(nil)
	_ *v1.ImportPreviewFolder                   = (*ImportPreviewFolder)(nil)
	_ *v1.ImportPreviewVideo                    = (*ImportPreviewVideo)(nil)
	_ *v1.ImportPreviewCounts                   = (*ImportPreviewCounts)(nil)
	_ *v1.PreviewImportRequest                  = (*ImportPreviewParams)(nil)
	_ *v1.PreviewImportResponse                 = (*ImportPreviewResult)(nil)
	_ *v1.UpdateImportSourceCredentialsRequest  = (*ImportUpdateSourceCredentialsParams)(nil)
	_ *v1.UpdateImportSourceCredentialsResponse = (*ImportUpdateSourceCredentialsResult)(nil)
	_ *v1.ExportImportMappingRequest            = (*ImportExportMappingParams)(nil)
	_ *v1.ExportImportMappingResponse           = (*ImportExportMappingResult)(nil)

	_ *v1.BillingCheckoutSession             = (*BillingCheckoutSession)(nil)
	_ *v1.CreateBillingPortalSessionResponse = (*BillingPortalSessionResult)(nil)
	_ *v1.SignupAttribution                  = (*SignupAttribution)(nil)
)

// Enum aliases and each new value constant, checked against the generated
// value so a constant cannot point at the wrong value.
func TestSync552_EnumConstants(t *testing.T) {
	cases := []struct {
		got, want any
	}{
		{ProgressExportStatusUnspecified, v1.ProgressExportStatus_PROGRESS_EXPORT_STATUS_UNSPECIFIED},
		{ProgressExportStatusPending, v1.ProgressExportStatus_PROGRESS_EXPORT_STATUS_PENDING},
		{ProgressExportStatusReady, v1.ProgressExportStatus_PROGRESS_EXPORT_STATUS_READY},
		{ProgressExportStatusFailed, v1.ProgressExportStatus_PROGRESS_EXPORT_STATUS_FAILED},
		{ProgressExportStatusExpired, v1.ProgressExportStatus_PROGRESS_EXPORT_STATUS_EXPIRED},
		{VideoTruncationReasonUnspecified, v1.VideoTruncationReason_VIDEO_TRUNCATION_REASON_UNSPECIFIED},
		{VideoTruncationReasonFreeTierLimit, v1.VideoTruncationReason_VIDEO_TRUNCATION_REASON_FREE_TIER_LIMIT},
		{ImportSourceTypeVimeo, v1.ImportSourceType_IMPORT_SOURCE_TYPE_VIMEO},
		{ImportPauseReasonSourceCredentialsInvalid, v1.ImportPauseReason_IMPORT_PAUSE_REASON_SOURCE_CREDENTIALS_INVALID},
		{ImportPauseReasonSourceCredentialsExpired, v1.ImportPauseReason_IMPORT_PAUSE_REASON_SOURCE_CREDENTIALS_EXPIRED},
		{ImportSourceSkipReasonUnspecified, v1.ImportSourceSkipReason_IMPORT_SOURCE_SKIP_REASON_UNSPECIFIED},
		{ImportSourceSkipReasonNoDownloadAccess, v1.ImportSourceSkipReason_IMPORT_SOURCE_SKIP_REASON_NO_DOWNLOAD_ACCESS},
		{ImportSourceSkipReasonNotOwner, v1.ImportSourceSkipReason_IMPORT_SOURCE_SKIP_REASON_NOT_OWNER},
		{ImportSourceSkipReasonSourceUnavailable, v1.ImportSourceSkipReason_IMPORT_SOURCE_SKIP_REASON_SOURCE_UNAVAILABLE},
		{ImportMappingFormatUnspecified, v1.ImportMappingFormat_IMPORT_MAPPING_FORMAT_UNSPECIFIED},
		{ImportMappingFormatCSV, v1.ImportMappingFormat_IMPORT_MAPPING_FORMAT_CSV},
		{ImportMappingFormatJSON, v1.ImportMappingFormat_IMPORT_MAPPING_FORMAT_JSON},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("constant %v != %v", c.got, c.want)
		}
	}
	var (
		_ v1.ProgressExportStatus   = ProgressExportStatus(0)
		_ v1.VideoTruncationReason  = VideoTruncationReason(0)
		_ v1.ImportSourceSkipReason = ImportSourceSkipReason(0)
		_ v1.ImportMappingFormat    = ImportMappingFormat(0)
	)
}

// The PlaybackSigningKeys facade has exactly the service's RPCs, and Videos
// reaches every new VideoService RPC.
func TestPlaybackSigningKeys_FacadeCoversEveryRPC(t *testing.T) {
	iface := reflect.TypeOf((*transcodelyv1connect.PlaybackSigningKeyServiceClient)(nil)).Elem()
	var want []string
	for i := range iface.NumMethod() {
		want = append(want, iface.Method(i).Name)
	}
	sort.Strings(want)
	facade := reflect.TypeOf(&PlaybackSigningKeys{})
	var got []string
	for i := range facade.NumMethod() {
		got = append(got, facade.Method(i).Name)
	}
	sort.Strings(got)
	if !reflect.DeepEqual(got, want) || len(want) != 4 {
		t.Errorf("facade methods = %v, want %v (4 RPCs)", got, want)
	}

	c, err := New("ak_test")
	if err != nil {
		t.Fatal(err)
	}
	if c.PlaybackSigningKeys == nil {
		t.Error("client.PlaybackSigningKeys is nil")
	}

	videos := reflect.TypeOf(&Videos{})
	for _, name := range []string{
		"CreatePlaybackToken", "GetViewerProgress", "ListViewerProgress", "DeleteViewerData",
		"SummarizeViewerProgress", "CreateProgressExport", "GetProgressExport",
	} {
		if _, ok := videos.MethodByName(name); !ok {
			t.Errorf("Videos has no %s method", name)
		}
	}
}

const pskPath = "/transcodely.v1.PlaybackSigningKeyService/"

const testPlaybackSecret = "pss_CANARYdGVzdC1zZWNyZXQtbm90LXJlYWwtMDAwMDAwMA"

const createdKeyJSON = `{"key":{"id":"psk_a1b2c3d4e5f6g7","object":"playback_signing_key","app_id":"app_k1l2m3n4o5",
	"name":"WordPress site","secret_hint":"0000","status":"active","created_at":"2026-11-29T10:00:00Z"},
	"secret":"` + testPlaybackSecret + `"}`

func TestPlaybackSigningKeys_Create_WireShapeAndOneTimeSecret(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: createdKeyJSON})
	res, err := client.PlaybackSigningKeys.Create(context.Background(), &PlaybackSigningKeyCreateParams{
		AppId: proto.String("app_k1l2m3n4o5"), Name: proto.String("WordPress site"),
	})
	if err != nil {
		t.Fatal(err)
	}
	req := ws.only(t)
	if req.Path != pskPath+"Create" {
		t.Errorf("path = %s", req.Path)
	}
	assertBody(t, req.Body, `{"app_id":"app_k1l2m3n4o5","name":"WordPress site"}`)
	if req.Headers.Get("Idempotency-Key") == "" {
		t.Error("Create sent no Idempotency-Key")
	}
	if res.GetSecret() != testPlaybackSecret {
		t.Errorf("secret = %q", res.GetSecret())
	}
	k := res.GetKey()
	if k.GetId() != "psk_a1b2c3d4e5f6g7" || k.GetStatus() != "active" || k.GetSecretHint() != "0000" || k.ExpiresAt != nil {
		t.Errorf("key = %+v", k)
	}
}

// A lost response retried: both attempts carry the same Idempotency-Key, so
// the API gates the second one and no second key is minted.
func TestPlaybackSigningKeys_Create_RetryReusesIdempotencyKey(t *testing.T) {
	unavailable := wireReply{status: http.StatusServiceUnavailable, body: `{"code":"unavailable","message":"try again"}`, headers: map[string]string{"Retry-After": "0"}}
	client, ws := newWireServerWith(t, []Option{WithMaxRetries(2)}, unavailable, wireReply{body: createdKeyJSON})
	if _, err := client.PlaybackSigningKeys.Create(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if len(ws.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(ws.reqs))
	}
	a, b := ws.reqs[0].Headers.Get("Idempotency-Key"), ws.reqs[1].Headers.Get("Idempotency-Key")
	if a == "" || a != b {
		t.Errorf("keys = %q, %q; want one non-empty key on both attempts", a, b)
	}
}

func TestPlaybackSigningKeys_ListRotateDelete(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"keys":[
		{"id":"psk_new0000000000","status":"active","rotated_from":"psk_old0000000000"},
		{"id":"psk_old0000000000","status":"expiring","expires_at":"2026-11-30T10:00:00Z","last_rotated_at":"2026-11-29T10:00:00Z"}]}`})
	it := client.PlaybackSigningKeys.List(context.Background(), &PlaybackSigningKeyListParams{AppId: proto.String("app_k1l2m3n4o5")})
	var ids []string
	for it.Next() {
		ids = append(ids, it.Current().GetId())
	}
	if err := it.Err(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []string{"psk_new0000000000", "psk_old0000000000"}) {
		t.Errorf("ids = %v", ids)
	}
	req := ws.only(t)
	if req.Path != pskPath+"List" {
		t.Errorf("path = %s", req.Path)
	}
	assertBody(t, req.Body, `{"app_id":"app_k1l2m3n4o5"}`)

	client, ws = newWireServer(t, wireReply{body: `{"key":{"id":"psk_new0000000000","status":"active","rotated_from":"psk_old0000000000"},
		"secret":"` + testPlaybackSecret + `","previous":{"id":"psk_old0000000000","status":"expired","expires_at":"2026-11-29T10:00:00Z"}}`})
	rot, err := client.PlaybackSigningKeys.Rotate(context.Background(), &PlaybackSigningKeyRotateParams{
		Id: "psk_old0000000000", ExpirePreviousIn: proto.Int32(0),
	})
	if err != nil {
		t.Fatal(err)
	}
	req = ws.only(t)
	if req.Path != pskPath+"Rotate" {
		t.Errorf("path = %s", req.Path)
	}
	// 0 is sent explicitly: it means "expire the old key now", not the
	// 86400 default.
	assertBody(t, req.Body, `{"id":"psk_old0000000000","expire_previous_in":0}`)
	if rot.GetSecret() != testPlaybackSecret || rot.GetKey().GetRotatedFrom() != "psk_old0000000000" || rot.GetPrevious().GetStatus() != "expired" {
		t.Errorf("rotate result = %+v", rot)
	}

	client, ws = newWireServer(t, wireReply{body: `{"key":{"id":"psk_old0000000000","status":"expired"}}`})
	k, err := client.PlaybackSigningKeys.Delete(context.Background(), "psk_old0000000000")
	if err != nil {
		t.Fatal(err)
	}
	req = ws.only(t)
	if req.Path != pskPath+"Delete" {
		t.Errorf("path = %s", req.Path)
	}
	assertBody(t, req.Body, `{"id":"psk_old0000000000"}`)
	if k.GetStatus() != "expired" {
		t.Errorf("deleted key = %+v", k)
	}
}

// Rotate sends no Idempotency-Key and is retried like any call. When the
// first attempt landed but its response was lost, the API refuses the retry
// (the key is already rotated) instead of rotating twice, and the caller sees
// that refusal typed, with its code.
func TestPlaybackSigningKeys_Rotate_RetryAfterLostResponseNeverRotatesTwice(t *testing.T) {
	unavailable := wireReply{status: http.StatusServiceUnavailable, body: `{"code":"unavailable","message":"try again"}`, headers: map[string]string{"Retry-After": "0"}}
	refused := wireReply{status: http.StatusBadRequest, code: "playback_signing_key_already_rotated",
		body: `{"code":"failed_precondition","message":"the playback signing key was already rotated"}`}
	client, ws := newWireServerWith(t, []Option{WithMaxRetries(2)}, unavailable, refused)
	_, err := client.PlaybackSigningKeys.Rotate(context.Background(), &PlaybackSigningKeyRotateParams{Id: "psk_old0000000000"})
	var pre *PreconditionError
	if !errors.As(err, &pre) || pre.ErrorCode() != "playback_signing_key_already_rotated" {
		t.Fatalf("Rotate error = %T %v, want *PreconditionError with playback_signing_key_already_rotated", err, err)
	}
	if len(ws.reqs) != 2 {
		t.Fatalf("requests = %d, want 2 (the 503 and one retry)", len(ws.reqs))
	}
	for i, r := range ws.reqs {
		if got := r.Headers.Get("Idempotency-Key"); got != "" {
			t.Errorf("attempt %d sent Idempotency-Key %q, want none", i, got)
		}
	}
}

func TestPlaybackSigningKeys_ErrorCodesSurfaceTyped(t *testing.T) {
	for _, c := range []struct {
		status int
		code   string
		call   func(*Client) error
		check  func(error) bool
	}{
		{http.StatusBadRequest, "playback_signing_key_limit_reached", func(c *Client) error {
			_, err := c.PlaybackSigningKeys.Create(context.Background(), nil)
			return err
		}, func(err error) bool { var e *PreconditionError; return errors.As(err, &e) }},
		{http.StatusBadRequest, "playback_signing_key_expired", func(c *Client) error {
			_, err := c.PlaybackSigningKeys.Rotate(context.Background(), &PlaybackSigningKeyRotateParams{Id: "psk_x"})
			return err
		}, func(err error) bool { var e *PreconditionError; return errors.As(err, &e) }},
		{http.StatusNotFound, "playback_signing_key_not_found", func(c *Client) error {
			_, err := c.PlaybackSigningKeys.Delete(context.Background(), "psk_x")
			return err
		}, func(err error) bool { var e *NotFoundError; return errors.As(err, &e) }},
		{http.StatusNotFound, "viewer_progress_not_found", func(c *Client) error {
			_, err := c.Videos.GetViewerProgress(context.Background(), &VideoGetViewerProgressParams{VideoId: "vid_x", ViewerId: "u"})
			return err
		}, func(err error) bool { var e *NotFoundError; return errors.As(err, &e) }},
		{http.StatusNotFound, "progress_export_not_found", func(c *Client) error {
			_, err := c.Videos.GetProgressExport(context.Background(), "pex_x")
			return err
		}, func(err error) bool { var e *NotFoundError; return errors.As(err, &e) }},
	} {
		t.Run(c.code, func(t *testing.T) {
			connectCode := map[int]string{http.StatusBadRequest: "failed_precondition", http.StatusNotFound: "not_found"}[c.status]
			client, _ := newWireServer(t, wireReply{status: c.status, code: c.code, body: `{"code":"` + connectCode + `","message":"refused"}`})
			err := c.call(client)
			if !c.check(err) {
				t.Fatalf("error = %T %v", err, err)
			}
			var e Error
			if !errors.As(err, &e) || e.ErrorCode() != c.code {
				t.Errorf("ErrorCode() = %v, want %s", err, c.code)
			}
		})
	}
}

// ---------- Videos: playback tokens and viewer progress ----------

func TestVideos_CreatePlaybackToken_WireShapeAndResult(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"token":"ptk_aaa.bbb.ccc","expires_at":"2026-12-01T14:00:00Z",
		"player_url":"https://play.transcodely.com/v/vid_a1b2c3d4e5f6g7?token=ptk_aaa.bbb.ccc"}`})
	res, err := client.Videos.CreatePlaybackToken(context.Background(), &VideoCreatePlaybackTokenParams{
		VideoId: "vid_a1b2c3d4e5f6g7", ViewerId: proto.String("user_8841"), ExpiresIn: proto.Int32(3600),
		OverlayText: proto.String("ana@example.com"), MaxResolution: proto.String("1080p"), CompleteAt: proto.Float64(0.8),
	})
	if err != nil {
		t.Fatal(err)
	}
	req := ws.only(t)
	if req.Path != videoPath+"CreatePlaybackToken" {
		t.Errorf("path = %s", req.Path)
	}
	assertBody(t, req.Body, `{"video_id":"vid_a1b2c3d4e5f6g7","viewer_id":"user_8841","expires_in":3600,
		"overlay_text":"ana@example.com","max_resolution":"1080p","complete_at":0.8}`)
	if res.GetToken() != "ptk_aaa.bbb.ccc" || !strings.HasSuffix(res.GetPlayerUrl(), "?token=ptk_aaa.bbb.ccc") ||
		res.GetExpiresAt().AsTime() != time.Date(2026, 12, 1, 14, 0, 0, 0, time.UTC) {
		t.Errorf("result = %+v", res)
	}
}

const progressJSON = `{"id":"vpg_a1b2c3d4e5f6g7","object":"viewer_progress","app_id":"app_k1l2m3n4o5",
	"video_id":"vid_a1b2c3d4e5f6g7","viewer_id":"user_8841","position_seconds":412.5,"played_seconds":540,
	"duration_seconds":613,"percent_played":0.88,"complete_threshold":0.9,"completed":false,
	"created_at":"2026-11-29T10:00:00Z","updated_at":"2026-11-29T10:05:00Z"}`

func TestVideos_GetViewerProgress_UnwrapsPlayedFields(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"progress":` + progressJSON + `}`})
	p, err := client.Videos.GetViewerProgress(context.Background(), &VideoGetViewerProgressParams{VideoId: "vid_a1b2c3d4e5f6g7", ViewerId: "user_8841"})
	if err != nil {
		t.Fatal(err)
	}
	req := ws.only(t)
	if req.Path != videoPath+"GetViewerProgress" {
		t.Errorf("path = %s", req.Path)
	}
	assertBody(t, req.Body, `{"video_id":"vid_a1b2c3d4e5f6g7","viewer_id":"user_8841"}`)
	if p.GetPlayedSeconds() != 540 || p.GetPercentPlayed() != 0.88 || p.GetPositionSeconds() != 412.5 ||
		p.GetCompleteThreshold() != 0.9 || p.GetCompleted() || p.CompletedAt != nil {
		t.Errorf("progress = %+v", p)
	}
}

func TestVideos_ListViewerProgress_PagesWithPageToken(t *testing.T) {
	client, ws := newWireServer(t,
		wireReply{body: `{"progress":[` + progressJSON + `],"next_page_token":"tok2"}`},
		wireReply{body: `{"progress":[{"id":"vpg_second00000000"}]}`},
	)
	it := client.Videos.ListViewerProgress(context.Background(), &VideoListViewerProgressParams{
		ViewerId: "user_8841", PageSize: proto.Int32(1), Completed: proto.Bool(false),
		UpdatedAfter: timestamppb.New(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)),
	})
	var ids []string
	for it.Next() {
		ids = append(ids, it.Current().GetId())
	}
	if err := it.Err(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []string{"vpg_a1b2c3d4e5f6g7", "vpg_second00000000"}) {
		t.Errorf("ids = %v", ids)
	}
	if len(ws.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(ws.reqs))
	}
	assertBody(t, ws.reqs[0].Body, `{"viewer_id":"user_8841","page_size":1,"completed":false,"updated_after":"2026-11-01T00:00:00Z"}`)
	assertBody(t, ws.reqs[1].Body, `{"viewer_id":"user_8841","page_size":1,"completed":false,"updated_after":"2026-11-01T00:00:00Z","page_token":"tok2"}`)
}

func TestVideos_DeleteViewerDataAndSummary(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"deleted_count":7}`})
	res, err := client.Videos.DeleteViewerData(context.Background(), &VideoDeleteViewerDataParams{ViewerId: "user_8841"})
	if err != nil {
		t.Fatal(err)
	}
	req := ws.only(t)
	if req.Path != videoPath+"DeleteViewerData" || res.GetDeletedCount() != 7 {
		t.Errorf("path = %s, deleted = %d", req.Path, res.GetDeletedCount())
	}
	assertBody(t, req.Body, `{"viewer_id":"user_8841"}`)

	client, ws = newWireServer(t, wireReply{body: `{"summary":{"object":"viewer_progress_summary","video_count":2,"viewer_count":3,
		"viewers_completed_all":1,"videos":[{"video_id":"vid_a","title":"Lesson 1","viewers":3,"completed":2,"average_percent_played":0.75},
		{"video_id":"vid_b","title":"Lesson 2","viewers":0,"completed":0}]}}`})
	sum, err := client.Videos.SummarizeViewerProgress(context.Background(), &VideoSummarizeViewerProgressParams{Tag: proto.String("course:intro")})
	if err != nil {
		t.Fatal(err)
	}
	req = ws.only(t)
	if req.Path != videoPath+"SummarizeViewerProgress" {
		t.Errorf("path = %s", req.Path)
	}
	assertBody(t, req.Body, `{"tag":"course:intro","video_ids":[]}`)
	if sum.GetViewersCompletedAll() != 1 || len(sum.GetVideos()) != 2 ||
		sum.GetVideos()[0].GetAveragePercentPlayed() != 0.75 || sum.GetVideos()[1].AveragePercentPlayed != nil {
		t.Errorf("summary = %+v", sum)
	}
}

func TestVideos_ProgressExport_CreateAndGet(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"export":{"id":"pex_a1b2c3d4e5f6g7","object":"progress_export","status":"pending","tag":"course:intro","created_at":"2026-11-29T10:00:00Z"}}`})
	ex, err := client.Videos.CreateProgressExport(context.Background(), &VideoCreateProgressExportParams{Tag: proto.String("course:intro")})
	if err != nil {
		t.Fatal(err)
	}
	req := ws.only(t)
	if req.Path != videoPath+"CreateProgressExport" {
		t.Errorf("path = %s", req.Path)
	}
	assertBody(t, req.Body, `{"tag":"course:intro"}`)
	if req.Headers.Get("Idempotency-Key") != "" {
		t.Error("CreateProgressExport sent an Idempotency-Key; see its doc comment for why it must not")
	}
	if ex.GetId() != "pex_a1b2c3d4e5f6g7" || ex.GetStatus() != ProgressExportStatusPending {
		t.Errorf("export = %+v", ex)
	}

	client, ws = newWireServer(t, wireReply{body: `{"export":{"id":"pex_a1b2c3d4e5f6g7","status":"ready","row_count":"42",
		"download_url":"https://files.example/x.csv?sig=abc","download_url_expires_at":"2026-11-29T11:00:00Z"}}`})
	ex, err = client.Videos.GetProgressExport(context.Background(), "pex_a1b2c3d4e5f6g7")
	if err != nil {
		t.Fatal(err)
	}
	req = ws.only(t)
	if req.Path != videoPath+"GetProgressExport" {
		t.Errorf("path = %s", req.Path)
	}
	assertBody(t, req.Body, `{"id":"pex_a1b2c3d4e5f6g7"}`)
	if ex.GetStatus() != ProgressExportStatusReady || ex.GetRowCount() != 42 || ex.GetDownloadUrl() == "" {
		t.Errorf("export = %+v", ex)
	}
}

// progress_export_rate_limited is a 429 whose code names a rate limit, so
// the client's retry rule (train 1: retry a 429 only when its code is empty,
// resource_exhausted, or contains "rate_limit") retries it. This pins that
// behaviour; the rule itself is unchanged.
func TestVideos_CreateProgressExport_RateLimitedIsRetriedThenTyped(t *testing.T) {
	limited := wireReply{status: http.StatusTooManyRequests, code: "progress_export_rate_limited",
		body: `{"code":"resource_exhausted","message":"5 exports in the last hour"}`, headers: map[string]string{"Retry-After": "0"}}
	client, ws := newWireServerWith(t, []Option{WithMaxRetries(2)}, limited)
	_, err := client.Videos.CreateProgressExport(context.Background(), &VideoCreateProgressExportParams{VideoId: proto.String("vid_a")})
	var rl *RateLimitError
	if !errors.As(err, &rl) || rl.ErrorCode() != "progress_export_rate_limited" {
		t.Fatalf("error = %T %v, want *RateLimitError with progress_export_rate_limited", err, err)
	}
	if len(ws.reqs) != 3 {
		t.Errorf("requests = %d, want 3 (the first try and 2 retries)", len(ws.reqs))
	}
}

// Video.truncation and App.effective_limits decode from the wire.
func TestTruncationAndEffectiveLimitsDecode(t *testing.T) {
	client, _ := newWireServer(t, wireReply{body: `{"video":{"id":"vid_a","truncation":{"reason":"free_tier_limit",
		"source_duration_seconds":3600,"encoded_duration_seconds":300}}}`})
	v, err := client.Videos.Get(context.Background(), "vid_a")
	if err != nil {
		t.Fatal(err)
	}
	tr := v.GetTruncation()
	if tr.GetReason() != VideoTruncationReasonFreeTierLimit || tr.GetSourceDurationSeconds() != 3600 || tr.GetEncodedDurationSeconds() != 300 {
		t.Errorf("truncation = %+v", tr)
	}

	client, _ = newWireServer(t, wireReply{body: `{"app":{"id":"app_k1l2m3n4o5"},"effective_limits":{"max_output_duration_seconds":300,
		"allowed_quality_tiers":["economy","standard"],"free_tier":true}}`})
	lim, err := client.Apps.GetEffectiveLimits(context.Background(), "app_k1l2m3n4o5")
	if err != nil {
		t.Fatal(err)
	}
	if lim.GetMaxOutputDurationSeconds() != 300 || !lim.GetFreeTier() ||
		!reflect.DeepEqual(lim.GetAllowedQualityTiers(), []QualityTier{QualityTierEconomy, QualityTierStandard}) {
		t.Errorf("effective limits = %+v", lim)
	}
}

// Embed domains pass straight through Apps.UpdateHostingConfig, and the
// clear flag goes next to hosting_config.
func TestApps_UpdateHostingConfig_EmbedDomains(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"app":{"id":"app_k1l2m3n4o5","hosting_config":{"allowed_embed_domains":["example.com","*.example.com"]}}}`})
	app, err := client.Apps.UpdateHostingConfig(context.Background(), &AppUpdateHostingConfigParams{
		Id: "app_k1l2m3n4o5", HostingConfig: &HostingConfig{AllowedEmbedDomains: []string{"example.com", "*.example.com"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	body := ws.only(t).Body
	hc, _ := body["hosting_config"].(map[string]any)
	if !reflect.DeepEqual(hc["allowed_embed_domains"], []any{"example.com", "*.example.com"}) || body["clear_allowed_embed_domains"] != false {
		t.Errorf("request body = %v", body)
	}
	if !reflect.DeepEqual(app.GetHostingConfig().GetAllowedEmbedDomains(), []string{"example.com", "*.example.com"}) {
		t.Errorf("app = %+v", app)
	}

	client, ws = newWireServer(t, wireReply{body: `{"app":{"id":"app_k1l2m3n4o5"}}`})
	if _, err := client.Apps.UpdateHostingConfig(context.Background(), &AppUpdateHostingConfigParams{
		Id: "app_k1l2m3n4o5", ClearAllowedEmbedDomains: true,
	}); err != nil {
		t.Fatal(err)
	}
	if body := ws.only(t).Body; body["clear_allowed_embed_domains"] != true {
		t.Errorf("request body = %v, want clear_allowed_embed_domains true", body)
	}
}

// ---------- Imports: Vimeo source (not available yet) ----------

const vimeoToken = "vimeo-CANARY-access-token-0000"

func TestImports_Preview_VimeoWireShapeAndRefusal(t *testing.T) {
	client, ws := newWireServer(t, wireReply{status: http.StatusBadRequest, code: "parameter_unsupported",
		body: `{"code":"invalid_argument","message":"Vimeo import is not available yet."}`})
	_, err := client.Imports.Preview(context.Background(), &ImportPreviewParams{
		Source: &ImportSource{Type: ImportSourceTypeVimeo, Vimeo: &VimeoImportSource{AccessToken: vimeoToken, FolderIds: []string{"123"}}},
	})
	var inv *InvalidRequestError
	if !errors.As(err, &inv) || inv.ErrorCode() != "parameter_unsupported" {
		t.Fatalf("error = %T %v, want *InvalidRequestError with parameter_unsupported", err, err)
	}
	if strings.Contains(fmt.Sprintf("%v %+v %#v", err, err, err), "CANARY") {
		t.Errorf("error carries the access token: %v", err)
	}
	req := ws.only(t)
	if req.Path != importPath+"Preview" {
		t.Errorf("path = %s", req.Path)
	}
	src, _ := req.Body["source"].(map[string]any)
	vimeo, _ := src["vimeo"].(map[string]any)
	if src["type"] != "vimeo" || vimeo["access_token"] != vimeoToken || !reflect.DeepEqual(vimeo["folder_ids"], []any{"123"}) {
		t.Errorf("request source = %v", src)
	}
}

func TestImports_Preview_DecodesThePreview(t *testing.T) {
	client, _ := newWireServer(t, wireReply{body: `{"preview":{"account":{"id":"1","name":"Ana","plan":"pro"},
		"folders":[{"id":"9","name":"Course","video_count":2}],
		"videos":[{"source_id":"100","importable":true,"visibility":"unlisted","source_file":{"quality":"source","is_original":true,"size_bytes":"1000"}},
		          {"source_id":"101","importable":false,"reason":"no_download_access","reason_message":"no downloads"}],
		"counts":{"videos":2,"importable":1,"not_importable":{"no_download_access":1}}}}`})
	p, err := client.Imports.Preview(context.Background(), &ImportPreviewParams{})
	if err != nil {
		t.Fatal(err)
	}
	vids := p.GetVideos()
	if p.GetAccount().GetName() != "Ana" || len(vids) != 2 || !vids[0].GetSourceFile().GetIsOriginal() ||
		vids[0].GetSourceFile().GetSizeBytes() != 1000 || vids[1].GetReason() != ImportSourceSkipReasonNoDownloadAccess ||
		p.GetCounts().GetNotImportable()["no_download_access"] != 1 {
		t.Errorf("preview = %+v", p)
	}
}

func TestImports_UpdateSourceCredentialsAndExportMapping(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"import":{"id":"imp_a1b2c3d4e5f6","status":"running",
		"source":{"type":"vimeo","vimeo":{"access_token_set":true,"account_name":"Ana"}}}}`})
	imp, err := client.Imports.UpdateSourceCredentials(context.Background(), &ImportUpdateSourceCredentialsParams{
		Id: "imp_a1b2c3d4e5f6", Vimeo: &VimeoImportSource{AccessToken: vimeoToken},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := ws.only(t)
	if req.Path != importPath+"UpdateSourceCredentials" {
		t.Errorf("path = %s", req.Path)
	}
	if v, _ := req.Body["vimeo"].(map[string]any); req.Body["id"] != "imp_a1b2c3d4e5f6" || v["access_token"] != vimeoToken {
		t.Errorf("request body = %v", req.Body)
	}
	if imp.GetStatus() != ImportStatusRunning || !imp.GetSource().GetVimeo().GetAccessTokenSet() {
		t.Errorf("import = %+v", imp)
	}

	client, ws = newWireServer(t, wireReply{body: `{"content_type":"text/csv","filename":"imp_a1b2c3d4e5f6-mapping.csv",
		"content":"c291cmNlX2lkLHZpZGVvX2lkCjEyMyx2aWRfYTFiMmMzZDRlNWY2ZzcK"}`})
	m, err := client.Imports.ExportMapping(context.Background(), &ImportExportMappingParams{Id: "imp_a1b2c3d4e5f6", Format: ImportMappingFormatJSON})
	if err != nil {
		t.Fatal(err)
	}
	req = ws.only(t)
	if req.Path != importPath+"ExportMapping" || req.Body["format"] != "json" {
		t.Errorf("path = %s, body = %v", req.Path, req.Body)
	}
	if string(m.GetContent()) != "source_id,video_id\n123,vid_a1b2c3d4e5f6g7\n" || m.GetFilename() != "imp_a1b2c3d4e5f6-mapping.csv" {
		t.Errorf("mapping = %q %q", m.GetContent(), m.GetFilename())
	}
}

// ---------- Billing setup, sign-up attribution ----------

func TestBilling_CreatePaymentSetupSession_ReturnsCheckout(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"checkout":{"object":"billing_checkout_session","url":"https://pay.example/c/1","expires_at":"2026-11-29T11:00:00Z"}}`})
	res, err := client.Billing.CreatePaymentSetupSession(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if ws.only(t).Path != "/transcodely.v1.BillingService/CreateBillingPortalSession" {
		t.Errorf("path = %s", ws.reqs[0].Path)
	}
	if res.GetCheckout().GetUrl() != "https://pay.example/c/1" || res.Session != nil {
		t.Errorf("result = %+v", res)
	}

	// The older method can only return a portal session: nil here, and no
	// error, as its doc comment says.
	client, _ = newWireServer(t, wireReply{body: `{"checkout":{"url":"https://pay.example/c/1"}}`})
	s, err := client.Billing.CreateBillingPortalSession(context.Background())
	if err != nil || s != nil {
		t.Errorf("CreateBillingPortalSession = %v, %v; want nil, nil", s, err)
	}
}

func TestOrganizations_Create_SignupAttribution(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"organization":{"id":"org_f6g7h8i9j0"}}`})
	if _, err := client.Organizations.Create(context.Background(), &OrgCreateParams{
		Slug: "acme", DisplayName: "Acme", SignupAttribution: &SignupAttribution{UtmSource: "newsletter", LandingPath: "/pricing"},
	}); err != nil {
		t.Fatal(err)
	}
	attr, _ := ws.only(t).Body["signup_attribution"].(map[string]any)
	if attr["utm_source"] != "newsletter" || attr["landing_path"] != "/pricing" {
		t.Errorf("signup_attribution = %v", attr)
	}
}
