package transcodely

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// Every import and text-track message is re-exported, and each alias is the
// generated type itself. These declarations fail to compile if an alias is
// missing or points somewhere else.
var (
	_ *v1.Import               = (*Import)(nil)
	_ *v1.ImportSource         = (*ImportSource)(nil)
	_ *v1.ImportDefaults       = (*ImportDefaults)(nil)
	_ *v1.ImportTextTrackInput = (*ImportTextTrackInput)(nil)
	_ *v1.ImportItemInput      = (*ImportItemInput)(nil)
	_ *v1.ImportQuote          = (*ImportQuote)(nil)
	_ *v1.ImportCounts         = (*ImportCounts)(nil)
	_ *v1.ImportItem           = (*ImportItem)(nil)
	_ *v1.ImportItemError      = (*ImportItemError)(nil)
	_ *v1.ImportItemWarning    = (*ImportItemWarning)(nil)

	_ *v1.CreateImportRequest     = (*ImportCreateParams)(nil)
	_ *v1.CreateImportResponse    = (*ImportCreateResult)(nil)
	_ *v1.AddImportItemsRequest   = (*ImportAddItemsParams)(nil)
	_ *v1.AddImportItemsResponse  = (*ImportAddItemsResult)(nil)
	_ *v1.GetImportRequest        = (*ImportGetParams)(nil)
	_ *v1.GetImportResponse       = (*ImportGetResult)(nil)
	_ *v1.ListImportsRequest      = (*ImportListParams)(nil)
	_ *v1.ListImportsResponse     = (*ImportListResult)(nil)
	_ *v1.StartImportRequest      = (*ImportStartParams)(nil)
	_ *v1.StartImportResponse     = (*ImportStartResult)(nil)
	_ *v1.UpdateImportRequest     = (*ImportUpdateParams)(nil)
	_ *v1.UpdateImportResponse    = (*ImportUpdateResult)(nil)
	_ *v1.PauseImportRequest      = (*ImportPauseParams)(nil)
	_ *v1.PauseImportResponse     = (*ImportPauseResult)(nil)
	_ *v1.ResumeImportRequest     = (*ImportResumeParams)(nil)
	_ *v1.ResumeImportResponse    = (*ImportResumeResult)(nil)
	_ *v1.CancelImportRequest     = (*ImportCancelParams)(nil)
	_ *v1.CancelImportResponse    = (*ImportCancelResult)(nil)
	_ *v1.ListImportItemsRequest  = (*ImportItemListParams)(nil)
	_ *v1.ListImportItemsResponse = (*ImportItemListResult)(nil)

	_ v1.ImportStatus      = ImportStatusDraft
	_ v1.ImportPauseReason = ImportPauseReasonSpendCapReached
	_ v1.ImportItemStatus  = ImportItemStatusSkipped
	_ v1.ImportSourceType  = ImportSourceTypeURLs

	_ *v1.TextTrackSource                 = (*TextTrackSource)(nil)
	_ *v1.TextTrackSource_Url             = (*TextTrackSourceURL)(nil)
	_ *v1.TextTrackSource_Upload          = (*TextTrackSourceUpload)(nil)
	_ *v1.TextTrackUploadSource           = (*TextTrackUploadSource)(nil)
	_ *v1.CreateTextTrackRequest          = (*VideoCreateTextTrackParams)(nil)
	_ *v1.CreateTextTrackResponse         = (*VideoCreateTextTrackResult)(nil)
	_ *v1.CompleteTextTrackUploadRequest  = (*VideoCompleteTextTrackUploadParams)(nil)
	_ *v1.CompleteTextTrackUploadResponse = (*VideoCompleteTextTrackUploadResult)(nil)
	_ *v1.DeleteTextTrackRequest          = (*VideoDeleteTextTrackParams)(nil)
	_ *v1.DeleteTextTrackResponse         = (*VideoDeleteTextTrackResult)(nil)

	_ v1.VideoTextTrackStatus = VideoTextTrackStatusProcessing
)

// Every RPC on the generated ImportService client has a method of the same
// name on the facade, so a new RPC cannot ship unreachable.
func TestImports_FacadeCoversEveryRPC(t *testing.T) {
	iface := reflect.TypeOf((*transcodelyv1connect.ImportServiceClient)(nil)).Elem()
	if iface.NumMethod() != 13 {
		t.Fatalf("ImportServiceClient has %d methods, want 13", iface.NumMethod())
	}
	var want []string
	for i := range iface.NumMethod() {
		want = append(want, iface.Method(i).Name)
	}
	sort.Strings(want)

	facade := reflect.TypeOf(&Imports{})
	var got []string
	for i := range facade.NumMethod() {
		got = append(got, facade.Method(i).Name)
	}
	sort.Strings(got)

	if !reflect.DeepEqual(got, want) {
		t.Errorf("facade methods = %v, want %v (the RPC set on ImportServiceClient)", got, want)
	}
}

// The three text-track RPCs are reachable from the Videos facade.
func TestVideos_FacadeCoversTextTrackRPCs(t *testing.T) {
	facade := reflect.TypeOf(&Videos{})
	for _, name := range []string{"CreateTextTrack", "CompleteTextTrackUpload", "DeleteTextTrack"} {
		if _, ok := facade.MethodByName(name); !ok {
			t.Errorf("Videos has no %s method", name)
		}
	}
}

// ---------- wire harness ----------

type wireRequest struct {
	Path    string
	Body    map[string]any
	Headers http.Header
}

type wireReply struct {
	status  int
	code    string // error-code header, for errors
	body    string
	headers map[string]string
}

// wireServer records every request it receives and answers each with the next
// reply in order (the last one repeats).
type wireServer struct {
	mu      sync.Mutex
	reqs    []wireRequest
	replies []wireReply
}

func newWireServer(t *testing.T, replies ...wireReply) (*Client, *wireServer) {
	t.Helper()
	return newWireServerWith(t, []Option{WithMaxRetries(0)}, replies...)
}

func newWireServerWith(t *testing.T, opts []Option, replies ...wireReply) (*Client, *wireServer) {
	t.Helper()
	ws := &wireServer{replies: replies}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("request body is not a JSON object: %v (%s)", err, raw)
		}
		ws.mu.Lock()
		n := len(ws.reqs)
		ws.reqs = append(ws.reqs, wireRequest{Path: r.URL.Path, Body: body, Headers: r.Header.Clone()})
		reply := ws.replies[min(n, len(ws.replies)-1)]
		ws.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		if reply.code != "" {
			w.Header().Set("Error-Code", reply.code)
		}
		for k, v := range reply.headers {
			w.Header().Set(k, v)
		}
		status := reply.status
		if status == 0 {
			status = http.StatusOK
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply.body))
	}))
	t.Cleanup(srv.Close)
	client, err := New("ak_test", append([]Option{WithBaseURL(srv.URL)}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return client, ws
}

func (ws *wireServer) only(t *testing.T) wireRequest {
	t.Helper()
	ws.mu.Lock()
	defer ws.mu.Unlock()
	if len(ws.reqs) != 1 {
		t.Fatalf("requests = %d, want 1", len(ws.reqs))
	}
	return ws.reqs[0]
}

// assertBody compares the request body with want, both as decoded JSON, so
// the test pins exact snake_case names and lowercase enum strings.
func assertBody(t *testing.T, got map[string]any, want string) {
	t.Helper()
	var w map[string]any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("bad want JSON: %v", err)
	}
	if !reflect.DeepEqual(got, w) {
		g, _ := json.Marshal(got)
		t.Errorf("request body = %s\n                want %s", g, want)
	}
}

const importPath = "/transcodely.v1.ImportService/"

const draftImportJSON = `{"import":{
	"object":"import",
	"id":"imp_a1b2c3d4e5f6",
	"app_id":"app_k1l2m3n4o5",
	"status":"draft",
	"source":{"type":"urls"},
	"defaults":{"visibility":"unlisted","auto_captions":true,"tags":["imported"]},
	"max_spend_eur":25,
	"spent_eur":0,
	"reserved_eur":0,
	"quote":{"item_count":2,"known_duration_seconds":600,"unknown_duration_items":1,
		"estimated_encode_eur":1.25,"estimated_storage_eur_per_month":0.04,"currency":"EUR",
		"free_encode_seconds_applied":0},
	"counts":{"pending":2,"running":0,"succeeded":0,"failed":0,"skipped":1,"canceled":0},
	"created_at":"2026-11-28T10:00:00Z",
	"updated_at":"2026-11-28T10:00:00Z"
}}`

// ---------- Imports ----------

func TestImports_Create_WireShapeAndQuote(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: draftImportJSON})

	imp, err := client.Imports.Create(context.Background(), &ImportCreateParams{
		Source: &ImportSource{Type: ImportSourceTypeURLs},
		Defaults: &ImportDefaults{
			Visibility:       "unlisted",
			AutoCaptions:     true,
			AutoTranslations: []string{"deu"},
			Tags:             []string{"imported"},
		},
		Items: []*ImportItemInput{
			{Url: "https://cdn.example.com/a.mp4", ExternalId: "lesson-1", Title: "Lesson 1", DurationSeconds: proto.Float64(600)},
			{Url: "https://cdn.example.com/b.mp4", ExternalId: "lesson-2", TextTracks: []*ImportTextTrackInput{
				{Url: "https://cdn.example.com/b.en.vtt", Language: "en", Kind: "captions"},
			}},
		},
		MaxSpendEur: proto.Float64(25),
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	req := ws.only(t)
	if req.Path != importPath+"Create" {
		t.Errorf("path = %q", req.Path)
	}
	if req.Headers.Get("Idempotency-Key") == "" {
		t.Error("Create sent no Idempotency-Key")
	}
	// The SDK codec emits unpopulated fields; the API ignores zero values.
	// An unset message field (source.vimeo) is emitted as null, which the
	// API reads as absent.
	assertBody(t, req.Body, `{
		"app_id":"",
		"source":{"type":"urls","vimeo":null},
		"defaults":{"visibility":"unlisted","preset":"","auto_captions":true,"auto_translations":["deu"],"tags":["imported"]},
		"items":[
			{"url":"https://cdn.example.com/a.mp4","external_id":"lesson-1","title":"Lesson 1","description":"",
			 "tags":[],"duration_seconds":600,"visibility":"","text_tracks":[]},
			{"url":"https://cdn.example.com/b.mp4","external_id":"lesson-2","title":"","description":"",
			 "tags":[],"visibility":"",
			 "text_tracks":[{"url":"https://cdn.example.com/b.en.vtt","language":"en","kind":"captions"}]}
		],
		"max_spend_eur":25
	}`)

	if imp.GetId() != "imp_a1b2c3d4e5f6" || imp.GetStatus() != ImportStatusDraft {
		t.Errorf("import = %s / %v", imp.GetId(), imp.GetStatus())
	}
	if imp.GetSource().GetType() != ImportSourceTypeURLs {
		t.Errorf("source type = %v", imp.GetSource().GetType())
	}
	q := imp.GetQuote()
	if q.GetItemCount() != 2 || q.GetUnknownDurationItems() != 1 || q.GetEstimatedEncodeEur() != 1.25 ||
		q.GetEstimatedStorageEurPerMonth() != 0.04 || q.GetCurrency() != "EUR" {
		t.Errorf("quote = %+v", q)
	}
	if imp.GetCounts().GetSkipped() != 1 || imp.GetMaxSpendEur() != 25 {
		t.Errorf("counts/cap = %+v / %v", imp.GetCounts(), imp.GetMaxSpendEur())
	}
	if imp.PauseReason != nil {
		t.Errorf("pause_reason = %v on a draft, want absent", imp.GetPauseReason())
	}
}

func TestImports_AddItems_WireShape(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: draftImportJSON})
	imp, err := client.Imports.AddItems(context.Background(), &ImportAddItemsParams{
		Id:    "imp_a1b2c3d4e5f6",
		Items: []*ImportItemInput{{Url: "https://cdn.example.com/c.mp4", Visibility: "private"}},
	})
	if err != nil {
		t.Fatalf("AddItems: %v", err)
	}
	req := ws.only(t)
	if req.Path != importPath+"AddItems" {
		t.Errorf("path = %q", req.Path)
	}
	assertBody(t, req.Body, `{"app_id":"","id":"imp_a1b2c3d4e5f6","items":[{"url":"https://cdn.example.com/c.mp4","external_id":"","title":"",
		"description":"","tags":[],"visibility":"private","text_tracks":[]}]}`)
	if imp.GetQuote().GetItemCount() != 2 {
		t.Errorf("recomputed quote not surfaced: %+v", imp.GetQuote())
	}
}

func TestImports_StartAndUpdate_CarryTheCap(t *testing.T) {
	for _, tc := range []struct {
		name string
		call func(*Client) (*Import, error)
		path string
		body string
	}{
		{"Start", func(c *Client) (*Import, error) {
			return c.Imports.Start(context.Background(), &ImportStartParams{Id: "imp_a1b2c3d4e5f6", MaxSpendEur: proto.Float64(40)})
		}, "Start", `{"app_id":"","id":"imp_a1b2c3d4e5f6","max_spend_eur":40}`},
		{"Update", func(c *Client) (*Import, error) {
			return c.Imports.Update(context.Background(), &ImportUpdateParams{Id: "imp_a1b2c3d4e5f6", MaxSpendEur: 60.5})
		}, "Update", `{"app_id":"","id":"imp_a1b2c3d4e5f6","max_spend_eur":60.5}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, ws := newWireServer(t, wireReply{body: `{"import":{"id":"imp_a1b2c3d4e5f6","status":"running","max_spend_eur":40}}`})
			imp, err := tc.call(client)
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			req := ws.only(t)
			if req.Path != importPath+tc.path {
				t.Errorf("path = %q", req.Path)
			}
			assertBody(t, req.Body, tc.body)
			if imp.GetStatus() != ImportStatusRunning {
				t.Errorf("status = %v, want running", imp.GetStatus())
			}
		})
	}
}

func TestImports_ByID_WireShapeAndStatus(t *testing.T) {
	for _, tc := range []struct {
		rpc    string
		call   func(*Client, string) (*Import, error)
		reply  string
		status ImportStatus
		reason ImportPauseReason
	}{
		{"Get", func(c *Client, id string) (*Import, error) { return c.Imports.Get(context.Background(), id) },
			`{"import":{"id":"imp_a1b2c3d4e5f6","status":"paused","pause_reason":"spend_limit_reached"}}`, ImportStatusPaused, ImportPauseReasonSpendLimitReached},
		{"Pause", func(c *Client, id string) (*Import, error) { return c.Imports.Pause(context.Background(), id) },
			`{"import":{"id":"imp_a1b2c3d4e5f6","status":"paused","pause_reason":"manual"}}`, ImportStatusPaused, ImportPauseReasonManual},
		{"Resume", func(c *Client, id string) (*Import, error) { return c.Imports.Resume(context.Background(), id) },
			`{"import":{"id":"imp_a1b2c3d4e5f6","status":"running"}}`, ImportStatusRunning, ImportPauseReasonUnspecified},
		{"Cancel", func(c *Client, id string) (*Import, error) { return c.Imports.Cancel(context.Background(), id) },
			`{"import":{"id":"imp_a1b2c3d4e5f6","status":"canceled","canceled_at":"2026-11-28T11:00:00Z"}}`, ImportStatusCanceled, ImportPauseReasonUnspecified},
	} {
		t.Run(tc.rpc, func(t *testing.T) {
			client, ws := newWireServer(t, wireReply{body: tc.reply})
			imp, err := tc.call(client, "imp_a1b2c3d4e5f6")
			if err != nil {
				t.Fatalf("%s: %v", tc.rpc, err)
			}
			req := ws.only(t)
			if req.Path != importPath+tc.rpc {
				t.Errorf("path = %q", req.Path)
			}
			assertBody(t, req.Body, `{"app_id":"","id":"imp_a1b2c3d4e5f6"}`)
			if imp.GetStatus() != tc.status || imp.GetPauseReason() != tc.reason {
				t.Errorf("status/reason = %v/%v, want %v/%v", imp.GetStatus(), imp.GetPauseReason(), tc.status, tc.reason)
			}
		})
	}
}

func TestImports_List_PaginatesWithStatusFilter(t *testing.T) {
	client, ws := newWireServer(t,
		wireReply{body: `{"imports":[{"id":"imp_aaaaaaaaaaaa","status":"running"}],"pagination":{"next_cursor":"cur_2","has_more":true}}`},
		wireReply{body: `{"imports":[{"id":"imp_bbbbbbbbbbbb","status":"running"}],"pagination":{}}`},
	)
	running := ImportStatusRunning
	it := client.Imports.List(context.Background(), &ImportListParams{Status: &running, Pagination: &PaginationRequest{Limit: 1}})
	var ids []string
	for it.Next() {
		ids = append(ids, it.Current().GetId())
	}
	if err := it.Err(); err != nil {
		t.Fatalf("List: %v", err)
	}
	if !reflect.DeepEqual(ids, []string{"imp_aaaaaaaaaaaa", "imp_bbbbbbbbbbbb"}) {
		t.Errorf("ids = %v", ids)
	}
	if len(ws.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(ws.reqs))
	}
	if ws.reqs[0].Path != importPath+"List" {
		t.Errorf("path = %q", ws.reqs[0].Path)
	}
	assertBody(t, ws.reqs[0].Body, `{"app_id":"","status":"running","pagination":{"limit":1,"cursor":"","offset":0}}`)
	assertBody(t, ws.reqs[1].Body, `{"app_id":"","status":"running","pagination":{"limit":1,"cursor":"cur_2","offset":0}}`)
}

func TestImports_ListItems_WireShapeAndItemFields(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"items":[
		{"id":"imi_a1b2c3d4e5f6g7","import_id":"imp_a1b2c3d4e5f6","status":"failed",
		 "url":"https://cdn.example.com/a.mp4","external_id":"lesson-1",
		 "error":{"code":"input_not_found","message":"The source URL answered 404."},
		 "warnings":[{"code":"text_tracks_not_ingested","message":"Attach caption files with CreateTextTrack."}]},
		{"id":"imi_h8i9j0k1l2m3n4","import_id":"imp_a1b2c3d4e5f6","status":"skipped",
		 "duplicate_of_item_id":"imi_z9y8x7w6v5u4t3"}
	],"pagination":{}}`})
	failed := ImportItemStatusFailed
	it := client.Imports.ListItems(context.Background(), &ImportItemListParams{Id: "imp_a1b2c3d4e5f6", Status: &failed})
	var items []*ImportItem
	for it.Next() {
		items = append(items, it.Current())
	}
	if err := it.Err(); err != nil {
		t.Fatalf("ListItems: %v", err)
	}
	req := ws.only(t)
	if req.Path != importPath+"ListItems" {
		t.Errorf("path = %q", req.Path)
	}
	assertBody(t, req.Body, `{"app_id":"","id":"imp_a1b2c3d4e5f6","status":"failed","pagination":{"limit":0,"cursor":"","offset":0}}`)
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if items[0].GetStatus() != ImportItemStatusFailed || items[0].GetError().GetCode() != "input_not_found" ||
		items[0].GetWarnings()[0].GetCode() != "text_tracks_not_ingested" {
		t.Errorf("failed item = %+v", items[0])
	}
	if items[1].GetStatus() != ImportItemStatusSkipped || items[1].GetDuplicateOfItemId() != "imi_z9y8x7w6v5u4t3" {
		t.Errorf("skipped item = %+v", items[1])
	}
}

func TestImports_ErrorCodesSurfaceTyped(t *testing.T) {
	client, _ := newWireServer(t, wireReply{
		status: http.StatusNotFound, code: "import_not_found",
		body: `{"code":"not_found","message":"import not found"}`,
	})
	_, err := client.Imports.Get(context.Background(), "imp_missing00000")
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.ErrorCode() != "import_not_found" {
		t.Errorf("Get error = %T %v, want *NotFoundError with import_not_found", err, err)
	}

	client, _ = newWireServer(t, wireReply{
		status: http.StatusBadRequest, code: "import_invalid_state",
		body: `{"code":"failed_precondition","message":"the import is completed"}`,
	})
	_, err = client.Imports.Cancel(context.Background(), "imp_a1b2c3d4e5f6")
	var pre *PreconditionError
	if !errors.As(err, &pre) || pre.ErrorCode() != "import_invalid_state" {
		t.Errorf("Cancel error = %T %v, want *PreconditionError with import_invalid_state", err, err)
	}
}

// ---------- Videos text tracks ----------

const videoPath = "/transcodely.v1.VideoService/"

func TestVideos_CreateTextTrack_URLSource(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"text_track":{
		"id":"trk_a1b2c3d4e5f6g7","language":"eng","kind":"captions","label":"English (CC)",
		"format":"webvtt","status":"ready","uploaded":true,"in_manifest":true}}`})
	res, err := client.Videos.CreateTextTrack(context.Background(), &VideoCreateTextTrackParams{
		VideoId:  "vid_a1b2c3d4e5f6g7",
		Language: "en",
		Kind:     proto.String("captions"),
		Replace:  true,
		Source:   &TextTrackSource{Source: &TextTrackSourceURL{Url: "https://cdn.example.com/a.en.vtt"}},
	})
	if err != nil {
		t.Fatalf("CreateTextTrack: %v", err)
	}
	req := ws.only(t)
	if req.Path != videoPath+"CreateTextTrack" {
		t.Errorf("path = %q", req.Path)
	}
	assertBody(t, req.Body, `{"video_id":"vid_a1b2c3d4e5f6g7","language":"en","kind":"captions","replace":true,
		"source":{"url":"https://cdn.example.com/a.en.vtt"}}`)
	tr := res.GetTextTrack()
	if tr.GetId() != "trk_a1b2c3d4e5f6g7" || tr.GetStatus() != VideoTextTrackStatusReady || !tr.GetUploaded() || !tr.GetInManifest() {
		t.Errorf("track = %+v", tr)
	}
	if res.UploadUrl != nil {
		t.Errorf("upload_url = %q for a URL source, want absent", res.GetUploadUrl())
	}
}

func TestVideos_CreateTextTrack_UploadSource(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"text_track":{"id":"trk_a1b2c3d4e5f6g7","status":"processing","uploaded":true},
		"upload_url":"https://storage.example.com/put?sig=1","upload_url_expires_at":"2026-11-28T11:00:00Z"}`})
	res, err := client.Videos.CreateTextTrack(context.Background(), &VideoCreateTextTrackParams{
		VideoId:  "vid_a1b2c3d4e5f6g7",
		Language: "deu",
		Source:   &TextTrackSource{Source: &TextTrackSourceUpload{Upload: &TextTrackUploadSource{SizeBytes: 12345}}},
	})
	if err != nil {
		t.Fatalf("CreateTextTrack: %v", err)
	}
	// int64 travels as a JSON string under proto3 JSON.
	assertBody(t, ws.only(t).Body, `{"video_id":"vid_a1b2c3d4e5f6g7","language":"deu","replace":false,"source":{"upload":{"size_bytes":"12345"}}}`)
	if res.GetTextTrack().GetStatus() != VideoTextTrackStatusProcessing {
		t.Errorf("status = %v, want processing", res.GetTextTrack().GetStatus())
	}
	if res.GetUploadUrl() != "https://storage.example.com/put?sig=1" || res.GetUploadUrlExpiresAt().AsTime().IsZero() {
		t.Errorf("upload url/expiry = %q / %v", res.GetUploadUrl(), res.GetUploadUrlExpiresAt())
	}
}

func TestVideos_CreateTextTrack_InvalidFileIsTyped(t *testing.T) {
	client, _ := newWireServer(t, wireReply{
		status: http.StatusBadRequest, code: "text_track_invalid",
		body: `{"code":"invalid_argument","message":"cue 3 starts before cue 2 (line 14)"}`,
	})
	_, err := client.Videos.CreateTextTrack(context.Background(), &VideoCreateTextTrackParams{VideoId: "vid_a1b2c3d4e5f6g7"})
	var inv *InvalidRequestError
	if !errors.As(err, &inv) || inv.ErrorCode() != "text_track_invalid" {
		t.Errorf("error = %T %v, want *InvalidRequestError with text_track_invalid", err, err)
	}
}

func TestVideos_CompleteTextTrackUpload_WireShape(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"text_track":{"id":"trk_a1b2c3d4e5f6g7","status":"ready","uploaded":true}}`})
	tr, err := client.Videos.CompleteTextTrackUpload(context.Background(), &VideoCompleteTextTrackUploadParams{
		VideoId: "vid_a1b2c3d4e5f6g7", TextTrackId: "trk_a1b2c3d4e5f6g7",
	})
	if err != nil {
		t.Fatalf("CompleteTextTrackUpload: %v", err)
	}
	req := ws.only(t)
	if req.Path != videoPath+"CompleteTextTrackUpload" {
		t.Errorf("path = %q", req.Path)
	}
	assertBody(t, req.Body, `{"video_id":"vid_a1b2c3d4e5f6g7","text_track_id":"trk_a1b2c3d4e5f6g7"}`)
	if tr.GetStatus() != VideoTextTrackStatusReady {
		t.Errorf("status = %v, want ready", tr.GetStatus())
	}
}

func TestVideos_CompleteTextTrackUpload_MissingUploadIsTyped(t *testing.T) {
	client, _ := newWireServer(t, wireReply{
		status: http.StatusBadRequest, code: "text_track_upload_missing",
		body: `{"code":"failed_precondition","message":"no file was uploaded"}`,
	})
	_, err := client.Videos.CompleteTextTrackUpload(context.Background(), &VideoCompleteTextTrackUploadParams{
		VideoId: "vid_a1b2c3d4e5f6g7", TextTrackId: "trk_a1b2c3d4e5f6g7",
	})
	var pre *PreconditionError
	if !errors.As(err, &pre) || pre.ErrorCode() != "text_track_upload_missing" {
		t.Errorf("error = %T %v, want *PreconditionError with text_track_upload_missing", err, err)
	}
}

func TestVideos_DeleteTextTrack_WireShape(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"video":{"id":"vid_a1b2c3d4e5f6g7","status":"ready","text_tracks":[]}}`})
	v, err := client.Videos.DeleteTextTrack(context.Background(), &VideoDeleteTextTrackParams{
		VideoId: "vid_a1b2c3d4e5f6g7", TextTrackId: "trk_a1b2c3d4e5f6g7", AppId: proto.String("app_k1l2m3n4o5"),
	})
	if err != nil {
		t.Fatalf("DeleteTextTrack: %v", err)
	}
	req := ws.only(t)
	if req.Path != videoPath+"DeleteTextTrack" {
		t.Errorf("path = %q", req.Path)
	}
	assertBody(t, req.Body, `{"video_id":"vid_a1b2c3d4e5f6g7","text_track_id":"trk_a1b2c3d4e5f6g7","app_id":"app_k1l2m3n4o5"}`)
	if v.GetId() != "vid_a1b2c3d4e5f6g7" || v.GetStatus() != "ready" {
		t.Errorf("video = %s / %v", v.GetId(), v.GetStatus())
	}

	client, _ = newWireServer(t, wireReply{
		status: http.StatusNotFound, code: "text_track_not_found",
		body: `{"code":"not_found","message":"text track not found"}`,
	})
	_, err = client.Videos.DeleteTextTrack(context.Background(), &VideoDeleteTextTrackParams{VideoId: "vid_a1b2c3d4e5f6g7", TextTrackId: "trk_zzzzzzzzzzzzzz"})
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.ErrorCode() != "text_track_not_found" {
		t.Errorf("error = %T %v, want *NotFoundError with text_track_not_found", err, err)
	}
}

// ---------- idempotency ----------

// The import RPCs that change state are retried on transient failures, so
// each must carry an Idempotency-Key, and the SAME key on every attempt:
// otherwise a retry after a lost response appends the items twice
// (AddItems) or answers a spurious import_invalid_state (Start, Pause,
// Resume). The first answer here is a 503, the second a 200.
func TestImports_StateChangingRPCsSendOneIdempotencyKeyAcrossRetries(t *testing.T) {
	unavailable := wireReply{status: http.StatusServiceUnavailable, body: `{"code":"unavailable","message":"try again"}`, headers: map[string]string{"Retry-After": "0"}}
	ok := wireReply{body: draftImportJSON}
	for _, tc := range []struct {
		rpc  string
		call func(*Client) error
	}{
		{"Create", func(c *Client) error {
			_, err := c.Imports.Create(context.Background(), &ImportCreateParams{Items: []*ImportItemInput{{Url: "https://cdn.example.com/a.mp4"}}})
			return err
		}},
		{"AddItems", func(c *Client) error {
			_, err := c.Imports.AddItems(context.Background(), &ImportAddItemsParams{Id: "imp_a1b2c3d4e5f6", Items: []*ImportItemInput{{Url: "https://cdn.example.com/b.mp4"}}})
			return err
		}},
		{"Start", func(c *Client) error {
			_, err := c.Imports.Start(context.Background(), &ImportStartParams{Id: "imp_a1b2c3d4e5f6", MaxSpendEur: proto.Float64(10)})
			return err
		}},
		{"Pause", func(c *Client) error { _, err := c.Imports.Pause(context.Background(), "imp_a1b2c3d4e5f6"); return err }},
		{"Resume", func(c *Client) error {
			_, err := c.Imports.Resume(context.Background(), "imp_a1b2c3d4e5f6")
			return err
		}},
	} {
		t.Run(tc.rpc, func(t *testing.T) {
			client, ws := newWireServerWith(t, []Option{WithMaxRetries(2)}, unavailable, ok)
			if err := tc.call(client); err != nil {
				t.Fatalf("%s: %v", tc.rpc, err)
			}
			if len(ws.reqs) != 2 {
				t.Fatalf("requests = %d, want 2 (one 503, one retry)", len(ws.reqs))
			}
			first, second := ws.reqs[0].Headers.Get("Idempotency-Key"), ws.reqs[1].Headers.Get("Idempotency-Key")
			if first == "" {
				t.Fatalf("%s sent no Idempotency-Key", tc.rpc)
			}
			if second != first {
				t.Errorf("retry Idempotency-Key = %q, want the first attempt's %q", second, first)
			}
		})
	}
}

// Two separate calls get two different keys: the key identifies one logical
// call, not the procedure.
func TestImports_EachCallGetsItsOwnIdempotencyKey(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: draftImportJSON})
	for range 2 {
		if _, err := client.Imports.Pause(context.Background(), "imp_a1b2c3d4e5f6"); err != nil {
			t.Fatal(err)
		}
	}
	a, b := ws.reqs[0].Headers.Get("Idempotency-Key"), ws.reqs[1].Headers.Get("Idempotency-Key")
	if a == "" || a == b {
		t.Errorf("keys = %q, %q; want two different non-empty keys", a, b)
	}
}

// Reads never carry a key.
func TestImports_ReadsSendNoIdempotencyKey(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: draftImportJSON})
	if _, err := client.Imports.Get(context.Background(), "imp_a1b2c3d4e5f6"); err != nil {
		t.Fatal(err)
	}
	if got := ws.only(t).Headers.Get("Idempotency-Key"); got != "" {
		t.Errorf("Get sent Idempotency-Key %q, want none", got)
	}
}

// WithAutoIdempotency(false) turns the automatic key off.
func TestWithAutoIdempotencyFalse_SendsNoKey(t *testing.T) {
	client, ws := newWireServerWith(t, []Option{WithMaxRetries(0), WithAutoIdempotency(false)}, wireReply{body: draftImportJSON})
	if _, err := client.Imports.Create(context.Background(), &ImportCreateParams{}); err != nil {
		t.Fatal(err)
	}
	if got := ws.only(t).Headers.Get("Idempotency-Key"); got != "" {
		t.Errorf("Create sent Idempotency-Key %q with WithAutoIdempotency(false), want none", got)
	}
}
