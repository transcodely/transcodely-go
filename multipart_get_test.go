package transcodely

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
)

func TestVideos_GetMultipartUpload(t *testing.T) {
	client, ws := newWireServer(t, wireReply{body: `{"upload_id":"mpu_1","total_parts":3,"size_bytes":"20971520",` +
		`"uploaded_parts":[{"part_number":1,"etag":"\"abc\"","size_bytes":"8388608"}]}`})

	got, err := client.Videos.GetMultipartUpload(context.Background(), &MultipartGetParams{Id: "vid_a1b2c3d4e5f6g7"})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetUploadId() != "mpu_1" || got.GetTotalParts() != 3 || got.GetSizeBytes() != 20971520 {
		t.Errorf("upload = %v", got)
	}
	if len(got.GetUploadedParts()) != 1 {
		t.Fatalf("uploaded parts = %v, want one", got.GetUploadedParts())
	}
	var part *UploadedPart = got.GetUploadedParts()[0]
	// The quotes belong to the ETag: completion needs it unchanged.
	if part.GetPartNumber() != 1 || part.GetEtag() != `"abc"` || part.GetSizeBytes() != 8388608 {
		t.Errorf("part = %v", part)
	}

	req := ws.reqs[0]
	if req.Path != "/transcodely.v1.VideoService/GetMultipartUpload" {
		t.Errorf("path = %s", req.Path)
	}
	// An unset upload_id is left out: the API refuses an empty one.
	if want := map[string]any{"id": "vid_a1b2c3d4e5f6g7"}; !reflect.DeepEqual(req.Body, want) {
		t.Errorf("body = %v, want %v", req.Body, want)
	}
	if key := req.Headers.Get("Idempotency-Key"); key != "" {
		t.Errorf("a read carried Idempotency-Key %q", key)
	}
}

func TestVideos_GetMultipartUpload_NotOpen(t *testing.T) {
	client, ws := newWireServer(t, wireReply{
		status: http.StatusNotFound,
		code:   "multipart_upload_not_found",
		body:   `{"code":"not_found","message":"no open upload"}`,
	})
	uploadID := "mpu_1"
	_, err := client.Videos.GetMultipartUpload(context.Background(), &MultipartGetParams{Id: "vid_a1b2c3d4e5f6g7", UploadId: &uploadID})
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("err = %T %v, want *NotFoundError", err, err)
	}
	if got := ws.reqs[0].Body["upload_id"]; got != "mpu_1" {
		t.Errorf("upload_id = %v, want mpu_1", got)
	}
}
