package transcodely

import (
	"testing"

	"github.com/transcodely/transcodely-go/internal/codec"
	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
)

// These fail to compile if the alias is missing or points somewhere else.
var (
	_ *v1.InputTransfer = (*InputTransfer)(nil)
	_ *InputTransfer    = (&Job{}).GetInputTransfer()
)

func TestJob_InputTransfer_DecodesFromTheWire(t *testing.T) {
	decode := func(t *testing.T, payload string) *Job {
		t.Helper()
		var resp v1.WatchJobResponse
		if err := codec.NewProtoJSONCodec().Unmarshal([]byte(payload), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		return resp.GetJob()
	}

	t.Run("known size", func(t *testing.T) {
		job := decode(t, `{"event":"progress","job":{"id":"job_abc123def456","status":"pending",
			"input_transfer":{"bytes_received":"5368709120","total_bytes":"10737418240"}}}`)
		if got := job.GetInputTransfer().GetBytesReceived(); got != 5368709120 {
			t.Errorf("bytes_received = %d, want 5368709120", got)
		}
		if got := job.GetInputTransfer().GetTotalBytes(); got != 10737418240 {
			t.Errorf("total_bytes = %d, want 10737418240", got)
		}
	})

	t.Run("unknown size", func(t *testing.T) {
		job := decode(t, `{"event":"progress","job":{"id":"job_abc123def456","status":"pending",
			"input_transfer":{"bytes_received":"2048"}}}`)
		transfer := job.GetInputTransfer()
		if got := transfer.GetBytesReceived(); got != 2048 {
			t.Fatalf("bytes_received = %d, want 2048", got)
		}
		if transfer.TotalBytes != nil {
			t.Errorf("TotalBytes = %d, want nil", *transfer.TotalBytes)
		}
	})

	t.Run("absent outside the fetch", func(t *testing.T) {
		job := decode(t, `{"event":"progress","job":{"id":"job_abc123def456","status":"processing"}}`)
		if got := job.GetInputTransfer(); got != nil {
			t.Errorf("GetInputTransfer() = %v, want nil", got)
		}
	})
}
