package codec

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
)

// TestMarshalUploadProcessingAndExpiry pins processing as a lowercase enum and
// expires_at as snake_case on both upload creates and on CreateFromUrl.
func TestMarshalUploadProcessingAndExpiry(t *testing.T) {
	c := NewProtoJSONCodec()
	exp := timestamppb.New(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	for name, msg := range map[string]proto.Message{
		"CreateUpload":          &v1.CreateUploadRequest{Filename: "a.mp4", Processing: v1.UploadProcessing_UPLOAD_PROCESSING_NONE, ExpiresAt: exp},
		"CreateMultipartUpload": &v1.CreateMultipartUploadRequest{Filename: "a.mp4", Processing: v1.UploadProcessing_UPLOAD_PROCESSING_NONE, ExpiresAt: exp},
	} {
		m := marshalToMap(t, c, msg)
		if got := string(m["processing"]); got != `"none"` {
			t.Errorf("%s: processing = %s; payload: %v", name, got, m)
		}
		if got := string(m["expires_at"]); got != `"2027-01-01T00:00:00Z"` {
			t.Errorf("%s: expires_at = %s", name, got)
		}
	}
	m := marshalToMap(t, c, &v1.CreateFromUrlRequest{Url: "https://example.com/a.mp4", ExpiresAt: exp})
	if got := string(m["expires_at"]); got != `"2027-01-01T00:00:00Z"` {
		t.Errorf("CreateFromUrl: expires_at = %s", got)
	}
	m = marshalToMap(t, c, &v1.UpdateVideoRequest{Id: "vid_a", ClearExpiresAt: proto.Bool(true)})
	if got := string(m["clear_expires_at"]); got != "true" {
		t.Errorf("UpdateVideo: clear_expires_at = %s", got)
	}
	m = marshalToMap(t, c, &v1.GetOutputDownloadUrlRequest{JobId: "job_a", OutputId: "out_b"})
	if string(m["job_id"]) != `"job_a"` || string(m["output_id"]) != `"out_b"` {
		t.Errorf("GetOutputDownloadUrl request = %v", m)
	}
}

// TestUnmarshalUploadedVideoAndOutputDownload decodes the "uploaded" status,
// Video.expires_at and the output download response from the wire.
func TestUnmarshalUploadedVideoAndOutputDownload(t *testing.T) {
	c := NewProtoJSONCodec()
	var v v1.Video
	if err := c.Unmarshal([]byte(`{"id":"vid_a","status":"uploaded","expires_at":"2027-01-01T00:00:00Z"}`), &v); err != nil {
		t.Fatalf("unmarshal video: %v", err)
	}
	if v.GetStatus() != "uploaded" {
		t.Errorf("status = %q", v.GetStatus())
	}
	if !v.GetExpiresAt().AsTime().Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("expires_at = %v", v.GetExpiresAt())
	}

	var r v1.GetOutputDownloadUrlResponse
	body := `{"download_url":"https://s.example/o.mp4","expires_at":"2026-12-10T13:00:00Z","size_bytes":"2048","content_type":"video/mp4","filename":"o.mp4"}`
	if err := c.Unmarshal([]byte(body), &r); err != nil {
		t.Fatalf("unmarshal download: %v", err)
	}
	if r.GetDownloadUrl() != "https://s.example/o.mp4" || r.GetSizeBytes() != 2048 || r.GetContentType() != "video/mp4" || r.GetFilename() != "o.mp4" {
		t.Errorf("download = %+v", &r)
	}

	var u v1.CreateUploadRequest
	if err := c.Unmarshal([]byte(`{"filename":"a.mp4","processing":"none"}`), &u); err != nil {
		t.Fatalf("unmarshal upload: %v", err)
	}
	if u.GetProcessing() != v1.UploadProcessing_UPLOAD_PROCESSING_NONE {
		t.Errorf("processing = %v", u.GetProcessing())
	}
}
