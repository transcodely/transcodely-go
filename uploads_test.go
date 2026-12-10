package transcodely

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/transcodely/transcodely-go/internal/codec"
	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// ---------------------------------------------------------------------------
// Fakes
// ---------------------------------------------------------------------------

// fakeUploadRPC stands in for the upload RPCs. Part URLs have the form
// https://storage.test/part/<n>?sig=<generation>, so the storage fake can
// tell a re-signed URL from the original.
type fakeUploadRPC struct {
	mu sync.Mutex

	seeded      int // part URLs returned by CreateMultipartUpload
	urlGen      map[int]int
	gotCreate   *UploadCreateParams
	gotMulti    *MultipartCreateParams
	urlRequests [][]int32
	gotComplete *MultipartCompleteParams
	completeErr error
	aborts      int
	onAbort     func()
	singleDone  int
	calls       []string
}

func newFakeUploadRPC(seeded int) *fakeUploadRPC {
	return &fakeUploadRPC{seeded: seeded, urlGen: map[int]int{}}
}

func (f *fakeUploadRPC) record(name string) {
	f.mu.Lock()
	f.calls = append(f.calls, name)
	f.mu.Unlock()
}

func (f *fakeUploadRPC) partURL(n int) string {
	f.urlGen[n]++
	return fmt.Sprintf("https://storage.test/part/%d?sig=%d", n, f.urlGen[n])
}

func (f *fakeUploadRPC) CreateUpload(_ context.Context, p *UploadCreateParams) (*v1.CreateUploadResponse, error) {
	f.record("CreateUpload")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gotCreate = proto.Clone(p).(*UploadCreateParams)
	return &v1.CreateUploadResponse{Video: &v1.Video{Id: "vid_single"}, UploadUrl: "https://storage.test/single?sig=1"}, nil
}

func (f *fakeUploadRPC) CompleteUpload(_ context.Context, p *UploadCompleteParams) (*Video, error) {
	f.record("CompleteUpload")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.singleDone++
	return &v1.Video{Id: p.GetId(), Status: "processing"}, nil
}

func (f *fakeUploadRPC) CreateMultipartUpload(_ context.Context, p *MultipartCreateParams) (*v1.CreateMultipartUploadResponse, error) {
	f.record("CreateMultipartUpload")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gotMulti = proto.Clone(p).(*MultipartCreateParams)
	resp := &v1.CreateMultipartUploadResponse{Video: &v1.Video{Id: "vid_multi"}, UploadId: "up_1"}
	for n := 1; n <= min(f.seeded, int(p.GetTotalParts())); n++ {
		resp.Parts = append(resp.Parts, &v1.UploadPart{PartNumber: int32(n), UploadUrl: f.partURL(n)})
	}
	return resp, nil
}

func (f *fakeUploadRPC) GetUploadPartURLs(_ context.Context, p *MultipartPartURLsParams) (*v1.GetUploadPartUrlsResponse, error) {
	f.record("GetUploadPartURLs")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.urlRequests = append(f.urlRequests, append([]int32(nil), p.GetPartNumbers()...))
	resp := &v1.GetUploadPartUrlsResponse{}
	for _, n := range p.GetPartNumbers() {
		resp.Parts = append(resp.Parts, &v1.UploadPart{PartNumber: n, UploadUrl: f.partURL(int(n))})
	}
	return resp, nil
}

func (f *fakeUploadRPC) CompleteMultipartUpload(_ context.Context, p *MultipartCompleteParams) (*Video, error) {
	f.record("CompleteMultipartUpload")
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gotComplete = proto.Clone(p).(*MultipartCompleteParams)
	if f.completeErr != nil {
		return nil, f.completeErr
	}
	return &v1.Video{Id: p.GetId(), Status: "processing"}, nil
}

func (f *fakeUploadRPC) AbortMultipartUpload(ctx context.Context, _ *MultipartAbortParams) error {
	f.record("AbortMultipartUpload")
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if f.onAbort != nil {
		f.onAbort()
	}
	f.mu.Lock()
	f.aborts++
	f.mu.Unlock()
	return nil
}

func (f *fakeUploadRPC) called(name string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == name {
			n++
		}
	}
	return n
}

// storagePut is one PUT the fake storage endpoint received.
type storagePut struct {
	path   string
	query  string
	header http.Header
	body   []byte
}

// fakeStorage is an http.RoundTripper standing in for the storage host. Its
// handler decides each answer; by default it accepts and returns a quoted
// ETag of "etag-<path>".
type fakeStorage struct {
	mu       sync.Mutex
	puts     []storagePut
	inFlight int32
	maxSeen  int32
	handler  func(req *http.Request, put storagePut) (*http.Response, error)
}

func (s *fakeStorage) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
		_ = req.Body.Close()
	}
	put := storagePut{path: req.URL.Path, query: req.URL.RawQuery, header: req.Header.Clone(), body: body}
	s.mu.Lock()
	s.puts = append(s.puts, put)
	s.mu.Unlock()
	cur := atomic.AddInt32(&s.inFlight, 1)
	defer atomic.AddInt32(&s.inFlight, -1)
	for {
		seen := atomic.LoadInt32(&s.maxSeen)
		if cur <= seen || atomic.CompareAndSwapInt32(&s.maxSeen, seen, cur) {
			break
		}
	}
	if s.handler != nil {
		return s.handler(req, put)
	}
	return okETag(req, `"etag-`+strings.TrimPrefix(req.URL.Path, "/")+`"`), nil
}

func (s *fakeStorage) all() []storagePut {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]storagePut(nil), s.puts...)
}

func okETag(req *http.Request, etag string) *http.Response {
	h := http.Header{}
	if etag != "" {
		h.Set("ETag", etag)
	}
	return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader("")), Request: req}
}

func status(req *http.Request, code int) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("<Error/>")), Request: req}
}

func partOf(path string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(path, "/part/"))
	return n
}

func intp(n int) *int { return &n }

// fastParams sends storage PUTs to the given fake and keeps retry waits short.
func fastParams(storage *fakeStorage) *PutFileParams {
	return &PutFileParams{
		RetryBaseDelay:    time.Millisecond,
		StorageHTTPClient: &http.Client{Transport: storage},
	}
}

func payload(n int64) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i % 251)
	}
	return b
}

const mib = 1024 * 1024

// ---------------------------------------------------------------------------
// Pure helpers
// ---------------------------------------------------------------------------

func TestCalculatePartSize(t *testing.T) {
	if got := CalculatePartSize(100*mib, 0); got != DefaultPartSize {
		t.Errorf("default = %d, want %d", got, DefaultPartSize)
	}
	if got := CalculatePartSize(100*mib, 1); got != MinPartSize {
		t.Errorf("clamped = %d, want %d", got, MinPartSize)
	}
	big := MaxUploadSizeBytes
	got := CalculatePartSize(big, MinPartSize)
	if CalculateTotalParts(big, got) > MaxParts {
		t.Errorf("part size %d gives %d parts, over %d", got, CalculateTotalParts(big, got), MaxParts)
	}
	if got := CalculateTotalParts(1, MinPartSize); got != 1 {
		t.Errorf("total parts of 1 byte = %d, want 1", got)
	}
	if got := CalculateTotalParts(11*mib, 5*mib); got != 3 {
		t.Errorf("total parts = %d, want 3", got)
	}
}

func TestContentTypeForFilename(t *testing.T) {
	for name, want := range map[string]string{
		"a.mp4": "video/mp4", "B.MOV": "video/quicktime", "c.mkv": "video/x-matroska",
		"noext": "application/octet-stream", "x.bin": "application/octet-stream",
	} {
		if got := ContentTypeForFilename(name); got != want {
			t.Errorf("ContentTypeForFilename(%q) = %q, want %q", name, got, want)
		}
	}
}

// Every create option of a single upload must exist, with the same shape, on
// the multipart create, or PutFile would silently drop it for large files.
func TestCopySharedFields_EveryUploadFieldReachesMultipart(t *testing.T) {
	src := (&UploadCreateParams{}).ProtoReflect().Descriptor().Fields()
	dst := (&MultipartCreateParams{}).ProtoReflect().Descriptor().Fields()
	for i := 0; i < src.Len(); i++ {
		fd := src.Get(i)
		df := dst.ByName(fd.Name())
		if df == nil {
			t.Errorf("MultipartCreateParams has no field %q", fd.Name())
			continue
		}
		if !sameFieldShape(fd, df) {
			t.Errorf("field %q differs in shape between the two create requests", fd.Name())
		}
	}
}

// ---------------------------------------------------------------------------
// Single PUT
// ---------------------------------------------------------------------------

func TestPutFile_SinglePut(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "talk.mp4")
	data := payload(1234)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	rpc := newFakeUploadRPC(0)
	storage := &fakeStorage{}
	params := fastParams(storage)
	params.Video = &UploadCreateParams{Title: proto.String("Talk"), AutoCaptions: proto.Bool(true)}
	var progress []UploadProgress
	params.OnProgress = func(p UploadProgress) { progress = append(progress, p) }

	video, err := newUploads(rpc).PutFile(context.Background(), path, params)
	if err != nil {
		t.Fatalf("PutFile: %v", err)
	}
	if video.GetId() != "vid_single" {
		t.Errorf("video = %q", video.GetId())
	}
	c := rpc.gotCreate
	if c.GetFilename() != "talk.mp4" || c.GetContentType() != "video/mp4" || c.GetSizeBytes() != 1234 {
		t.Errorf("create = %v", c)
	}
	if c.GetTitle() != "Talk" || !c.GetAutoCaptions() {
		t.Errorf("create options not passed through: %v", c)
	}
	if params.Video.GetSizeBytes() != 0 || params.Video.GetFilename() != "" {
		t.Error("PutFile mutated the caller's params.Video")
	}
	puts := storage.all()
	if len(puts) != 1 || !bytes.Equal(puts[0].body, data) || puts[0].header.Get("Content-Type") != "video/mp4" {
		t.Fatalf("storage puts = %d", len(puts))
	}
	if rpc.singleDone != 1 {
		t.Error("CompleteUpload not called")
	}
	if len(progress) != 2 || progress[0].Percent != 0 || progress[1].Percent != 100 || progress[1].PartsCompleted != 1 {
		t.Errorf("progress = %+v", progress)
	}
}

func TestPut_ReaderNeedsFilename(t *testing.T) {
	rpc := newFakeUploadRPC(0)
	_, err := newUploads(rpc).Put(context.Background(), bytes.NewReader(payload(10)), 10, fastParams(&fakeStorage{}))
	var upErr *UploadError
	if !errors.As(err, &upErr) || !strings.Contains(err.Error(), "filename") {
		t.Fatalf("err = %v, want an UploadError naming the filename", err)
	}
	if len(rpc.calls) != 0 {
		t.Errorf("RPCs were made: %v", rpc.calls)
	}
}

func TestPut_ReaderSizeMismatchRefused(t *testing.T) {
	for _, tc := range []struct {
		name     string
		data     int64
		declared int64
	}{{"longer", 20, 10}, {"shorter", 5, 10}} {
		t.Run(tc.name, func(t *testing.T) {
			rpc := newFakeUploadRPC(0)
			params := fastParams(&fakeStorage{})
			params.Video = &UploadCreateParams{Filename: "a.mp4"}
			_, err := newUploads(rpc).Put(context.Background(), bytes.NewReader(payload(tc.data)), tc.declared, params)
			var upErr *UploadError
			if !errors.As(err, &upErr) || !strings.Contains(err.Error(), "changed while being uploaded") {
				t.Fatalf("err = %v", err)
			}
			if rpc.called("CreateUpload") != 0 {
				t.Error("CreateUpload was called for a source of the wrong size")
			}
		})
	}
}

func TestPut_EmptyAndOversizedRefused(t *testing.T) {
	rpc := newFakeUploadRPC(0)
	params := fastParams(&fakeStorage{})
	params.Video = &UploadCreateParams{Filename: "a.mp4"}
	if _, err := newUploads(rpc).Put(context.Background(), bytes.NewReader(nil), 0, params); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("empty: err = %v", err)
	}
	if _, err := newUploads(rpc).Put(context.Background(), bytes.NewReader(nil), MaxUploadSizeBytes+1, params); err == nil || !strings.Contains(err.Error(), "5 GB") {
		t.Errorf("oversized: err = %v", err)
	}
	if len(rpc.calls) != 0 {
		t.Errorf("RPCs were made: %v", rpc.calls)
	}
}

func TestPut_FilenameLengthCountsCharacters(t *testing.T) {
	rpc := newFakeUploadRPC(0)
	params := fastParams(&fakeStorage{})
	// 255 two-byte characters: 510 bytes, but within the limit.
	params.Video = &UploadCreateParams{Filename: strings.Repeat("é", 251) + ".mp4"}
	if _, err := newUploads(rpc).Put(context.Background(), bytes.NewReader(payload(3)), 3, params); err != nil {
		t.Fatalf("255 characters refused: %v", err)
	}
	params.Video = &UploadCreateParams{Filename: strings.Repeat("a", 252) + ".mp4"}
	if _, err := newUploads(rpc).Put(context.Background(), bytes.NewReader(payload(3)), 3, params); err == nil {
		t.Fatal("256 characters accepted")
	}
}

func TestPut_OutOfRangeNumbersRefusedUpFront(t *testing.T) {
	cases := map[string]func(*PutFileParams){
		"part size":   func(p *PutFileParams) { p.PartSize = -1 },
		"concurrency": func(p *PutFileParams) { p.Concurrency = -1 },
		"max retries": func(p *PutFileParams) { p.MaxRetries = intp(-1) },
		"base delay":  func(p *PutFileParams) { p.RetryBaseDelay = -time.Second },
		"timeout":     func(p *PutFileParams) { p.PartTimeout = -time.Second },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			rpc := newFakeUploadRPC(0)
			params := fastParams(&fakeStorage{})
			params.Video = &UploadCreateParams{Filename: "a.mp4"}
			mutate(params)
			if _, err := newUploads(rpc).Put(context.Background(), bytes.NewReader(payload(3)), 3, params); err == nil {
				t.Fatal("accepted")
			}
			if _, err := newUploads(rpc).PutFile(context.Background(), "/does/not/matter.mp4", params); err == nil || errors.Is(err, os.ErrNotExist) {
				t.Fatalf("PutFile err = %v, want a validation error before the file is opened", err)
			}
			if len(rpc.calls) != 0 {
				t.Errorf("RPCs were made: %v", rpc.calls)
			}
		})
	}
	rpc := newFakeUploadRPC(0)
	if _, err := newUploads(rpc).Put(context.Background(), bytes.NewReader(nil), -1, &PutFileParams{}); err == nil {
		t.Error("negative size accepted")
	}
}

func putSingle(t *testing.T, storage *fakeStorage, params func(*PutFileParams)) (*fakeUploadRPC, error) {
	t.Helper()
	rpc := newFakeUploadRPC(0)
	p := fastParams(storage)
	p.Video = &UploadCreateParams{Filename: "a.mp4"}
	if params != nil {
		params(p)
	}
	_, err := newUploads(rpc).Put(context.Background(), bytes.NewReader(payload(100)), 100, p)
	return rpc, err
}

func TestPut_SinglePutRetries5xx(t *testing.T) {
	var n int32
	storage := &fakeStorage{handler: func(req *http.Request, _ storagePut) (*http.Response, error) {
		if atomic.AddInt32(&n, 1) < 3 {
			return status(req, 503), nil
		}
		return okETag(req, `"e"`), nil
	}}
	rpc, err := putSingle(t, storage, nil)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(storage.all()) != 3 || rpc.singleDone != 1 {
		t.Errorf("puts = %d, completes = %d", len(storage.all()), rpc.singleDone)
	}
}

func TestPut_SinglePutDoesNotRetry403(t *testing.T) {
	storage := &fakeStorage{handler: func(req *http.Request, _ storagePut) (*http.Response, error) {
		return status(req, 403), nil
	}}
	rpc, err := putSingle(t, storage, nil)
	var upErr *UploadError
	if !errors.As(err, &upErr) || upErr.HTTPStatus() != 403 {
		t.Fatalf("err = %v", err)
	}
	if len(storage.all()) != 1 || rpc.singleDone != 0 {
		t.Errorf("puts = %d, completes = %d", len(storage.all()), rpc.singleDone)
	}
}

func TestPut_MissingETagIsNotRetried(t *testing.T) {
	storage := &fakeStorage{handler: func(req *http.Request, _ storagePut) (*http.Response, error) {
		return okETag(req, ""), nil
	}}
	_, err := putSingle(t, storage, nil)
	if err == nil || !strings.Contains(err.Error(), "ETag") {
		t.Fatalf("err = %v", err)
	}
	if len(storage.all()) != 1 {
		t.Errorf("puts = %d, want 1", len(storage.all()))
	}
}

func TestPut_NetworkErrorIsRetriedThenGivesUp(t *testing.T) {
	storage := &fakeStorage{handler: func(*http.Request, storagePut) (*http.Response, error) {
		return nil, errors.New("connection reset by peer")
	}}
	_, err := putSingle(t, storage, func(p *PutFileParams) { p.MaxRetries = intp(2) })
	var upErr *UploadError
	if !errors.As(err, &upErr) || !strings.Contains(err.Error(), "connection reset") {
		t.Fatalf("err = %v", err)
	}
	if len(storage.all()) != 3 {
		t.Errorf("puts = %d, want 3 (1 + 2 retries)", len(storage.all()))
	}
}

func TestPut_ZeroRetriesIsOneAttempt(t *testing.T) {
	storage := &fakeStorage{handler: func(req *http.Request, _ storagePut) (*http.Response, error) {
		return status(req, 500), nil
	}}
	_, err := putSingle(t, storage, func(p *PutFileParams) { p.MaxRetries = intp(0) })
	var upErr *UploadError
	if !errors.As(err, &upErr) || upErr.HTTPStatus() != 500 {
		t.Fatalf("err = %v", err)
	}
	if len(storage.all()) != 1 {
		t.Errorf("puts = %d, want 1", len(storage.all()))
	}
}

// ---------------------------------------------------------------------------
// Multipart
// ---------------------------------------------------------------------------

// multipartSize is 3 parts at the 5 MiB minimum: two full, one short.
var multipartSize = int64(2*MinPartSize + 1234)

func putMultipart(t *testing.T, rpc *fakeUploadRPC, storage *fakeStorage, ctx context.Context, mutate func(*PutFileParams)) (*Video, error) {
	t.Helper()
	p := fastParams(storage)
	p.PartSize = MinPartSize
	p.Video = &UploadCreateParams{Filename: "big.mov"}
	if mutate != nil {
		mutate(p)
	}
	return newUploads(rpc).Put(ctx, bytes.NewReader(payload(multipartSize)), multipartSize, p)
}

func TestPut_MultipartPartsProgressAndComplete(t *testing.T) {
	rpc := newFakeUploadRPC(50)
	storage := &fakeStorage{}
	var mu sync.Mutex
	var progress []UploadProgress
	video, err := putMultipart(t, rpc, storage, context.Background(), func(p *PutFileParams) {
		p.Video.Title = proto.String("Big")
		p.Video.Tags = []string{"a", "b"}
		p.Video.Highlights = &HighlightsConfig{Enabled: true}
		p.Video.SourcePinned = proto.Bool(true)
		p.OnProgress = func(u UploadProgress) {
			mu.Lock()
			progress = append(progress, u)
			mu.Unlock()
		}
	})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if video.GetId() != "vid_multi" {
		t.Errorf("video = %q", video.GetId())
	}
	m := rpc.gotMulti
	if m.GetTotalParts() != 3 || m.GetPartSizeBytes() != MinPartSize || m.GetSizeBytes() != multipartSize ||
		m.GetFilename() != "big.mov" || m.GetContentType() != "video/quicktime" {
		t.Errorf("multipart create = %v", m)
	}
	if m.GetTitle() != "Big" || len(m.GetTags()) != 2 || !m.GetHighlights().GetEnabled() || !m.GetSourcePinned() {
		t.Errorf("create options not carried onto the multipart create: %v", m)
	}

	// Every part landed once with its own bytes.
	whole := payload(multipartSize)
	puts := storage.all()
	if len(puts) != 3 {
		t.Fatalf("puts = %d, want 3", len(puts))
	}
	for _, put := range puts {
		n := partOf(put.path)
		start := int64(n-1) * MinPartSize
		end := min(start+MinPartSize, multipartSize)
		if !bytes.Equal(put.body, whole[start:end]) {
			t.Errorf("part %d body mismatch", n)
		}
	}

	// Complete got bare (unquoted) ETags in part order.
	parts := rpc.gotComplete.GetParts()
	if len(parts) != 3 {
		t.Fatalf("complete parts = %d", len(parts))
	}
	for i, p := range parts {
		if int(p.GetPartNumber()) != i+1 || p.GetEtag() != fmt.Sprintf("etag-part/%d", i+1) {
			t.Errorf("complete part %d = %v", i, p)
		}
	}
	if rpc.aborts != 0 {
		t.Error("a successful upload was aborted")
	}

	if len(progress) != 4 || progress[0].PartsCompleted != 0 || progress[3].PartsCompleted != 3 || progress[3].Percent != 100 {
		t.Errorf("progress = %+v", progress)
	}
	for i := 1; i < len(progress); i++ {
		if progress[i].UploadedBytes <= progress[i-1].UploadedBytes {
			t.Errorf("progress not increasing: %+v", progress)
		}
	}
}

func TestPut_MultipartUnseededURLsFetchedInOneBatch(t *testing.T) {
	rpc := newFakeUploadRPC(1)
	if _, err := putMultipart(t, rpc, &fakeStorage{}, context.Background(), func(p *PutFileParams) { p.Concurrency = 1 }); err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(rpc.urlRequests) != 1 || fmt.Sprint(rpc.urlRequests[0]) != "[2 3]" {
		t.Errorf("url requests = %v, want one batch [2 3]", rpc.urlRequests)
	}
}

func TestPut_MultipartExpiredURLIsResigned(t *testing.T) {
	rpc := newFakeUploadRPC(50)
	storage := &fakeStorage{handler: func(req *http.Request, put storagePut) (*http.Response, error) {
		if put.path == "/part/2" && put.query == "sig=1" {
			return status(req, 403), nil
		}
		return okETag(req, `"ok"`), nil
	}}
	if _, err := putMultipart(t, rpc, storage, context.Background(), nil); err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(rpc.urlRequests) != 1 || fmt.Sprint(rpc.urlRequests[0]) != "[2]" {
		t.Errorf("url requests = %v, want a re-sign of part 2", rpc.urlRequests)
	}
	var resent bool
	for _, put := range storage.all() {
		if put.path == "/part/2" && put.query == "sig=2" {
			resent = true
		}
	}
	if !resent {
		t.Error("part 2 was not re-sent on the re-signed URL")
	}
}

func TestPut_MultipartConcurrencyCappedAndBounded(t *testing.T) {
	rpc := newFakeUploadRPC(50)
	release := make(chan struct{})
	storage := &fakeStorage{}
	storage.handler = func(req *http.Request, _ storagePut) (*http.Response, error) {
		<-release
		return okETag(req, `"e"`), nil
	}
	done := make(chan error, 1)
	go func() {
		_, err := putMultipart(t, rpc, storage, context.Background(), func(p *PutFileParams) { p.Concurrency = 2 })
		done <- err
	}()
	// Hold every PUT until two are in flight, then let them all go.
	for deadline := time.Now().Add(10 * time.Second); atomic.LoadInt32(&storage.inFlight) < 2 && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond)
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("err = %v", err)
	}
	if got := atomic.LoadInt32(&storage.maxSeen); got != 2 {
		t.Errorf("max parts in flight = %d, want 2", got)
	}
}

func TestPut_MultipartFailedPartAbortsAfterEveryPartSettled(t *testing.T) {
	rpc := newFakeUploadRPC(50)
	var slowDone atomic.Bool
	storage := &fakeStorage{handler: func(req *http.Request, put storagePut) (*http.Response, error) {
		switch put.path {
		case "/part/1":
			// Give part 2 time to be in flight, then fail for good.
			time.Sleep(20 * time.Millisecond)
			return status(req, 400), nil
		case "/part/2":
			// A slow part that ignores cancellation, as a PUT already on
			// the wire may: the abort must still wait for it.
			time.Sleep(150 * time.Millisecond)
			slowDone.Store(true)
			return okETag(req, `"e"`), nil
		}
		return okETag(req, `"e"`), nil
	}}
	var abortSawSlowDone atomic.Bool
	rpc.onAbort = func() { abortSawSlowDone.Store(slowDone.Load()) }

	_, err := putMultipart(t, rpc, storage, context.Background(), func(p *PutFileParams) { p.Concurrency = 3 })
	var upErr *UploadError
	if !errors.As(err, &upErr) || upErr.HTTPStatus() != 400 {
		t.Fatalf("err = %v, want the part's 400", err)
	}
	if rpc.aborts != 1 {
		t.Fatalf("aborts = %d, want 1", rpc.aborts)
	}
	if !abortSawSlowDone.Load() {
		t.Error("the upload was aborted while part 2 was still in flight")
	}
	if rpc.called("CompleteMultipartUpload") != 0 {
		t.Error("a failed upload was completed")
	}
}

func TestPut_MultipartRefusedCompleteAborts(t *testing.T) {
	rpc := newFakeUploadRPC(50)
	rpc.completeErr = &PreconditionError{baseError{code: "billing_past_due", msg: "pay up"}}
	_, err := putMultipart(t, rpc, &fakeStorage{}, context.Background(), nil)
	var pre *PreconditionError
	if !errors.As(err, &pre) {
		t.Fatalf("err = %v, want the complete call's own error", err)
	}
	if rpc.aborts != 1 {
		t.Errorf("aborts = %d, want 1", rpc.aborts)
	}
}

func TestPut_MultipartFailureCutsAnotherLanesBackoffShort(t *testing.T) {
	rpc := newFakeUploadRPC(50)
	storage := &fakeStorage{handler: func(req *http.Request, put storagePut) (*http.Response, error) {
		if put.path == "/part/1" {
			time.Sleep(30 * time.Millisecond)
			return status(req, 400), nil
		}
		// Part 2 keeps failing retryably and so sits in a long backoff.
		return status(req, 503), nil
	}}
	start := time.Now()
	_, err := putMultipart(t, rpc, storage, context.Background(), func(p *PutFileParams) {
		p.Concurrency = 2
		p.RetryBaseDelay = time.Minute
	})
	if err == nil {
		t.Fatal("upload succeeded")
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("took %s: a lane's backoff was not cut short", elapsed)
	}
	var upErr *UploadError
	if !errors.As(err, &upErr) || upErr.HTTPStatus() != 400 {
		t.Errorf("err = %v, want part 1's 400, not the stopped lane's error", err)
	}
	if rpc.aborts != 1 {
		t.Errorf("aborts = %d", rpc.aborts)
	}
}

func TestPut_CancelReturnsPromptlyAndAborts(t *testing.T) {
	rpc := newFakeUploadRPC(50)
	storage := &fakeStorage{handler: func(req *http.Request, _ storagePut) (*http.Response, error) {
		return status(req, 503), nil
	}}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)
	start := time.Now()
	_, err := putMultipart(t, rpc, storage, ctx, func(p *PutFileParams) {
		p.Concurrency = 2
		p.RetryBaseDelay = time.Minute
	})
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("took %s after cancel", elapsed)
	}
	var upErr *UploadError
	if !errors.Is(err, context.Canceled) || !errors.As(err, &upErr) {
		t.Fatalf("err = %v, want an UploadError wrapping context.Canceled", err)
	}
	if rpc.aborts != 1 {
		t.Errorf("aborts = %d, want 1 (the abort must not use the canceled context)", rpc.aborts)
	}
}

func TestPut_CancelInterruptsAPutInFlight(t *testing.T) {
	rpc := newFakeUploadRPC(50)
	storage := &fakeStorage{handler: func(req *http.Request, _ storagePut) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	}}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	_, err := putMultipart(t, rpc, storage, ctx, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if n := len(storage.all()); n > 4 {
		t.Errorf("puts = %d: canceled parts were retried", n)
	}
	if rpc.aborts != 1 {
		t.Errorf("aborts = %d", rpc.aborts)
	}
}

// ---------------------------------------------------------------------------
// Credentials stay off the storage host
// ---------------------------------------------------------------------------

// fakeVideoServer answers the upload RPCs in-process, behind the real
// Connect handler and the SDK's own codec, so a real Client can be driven
// end to end without a network.
type fakeVideoServer struct {
	transcodelyv1connect.UnimplementedVideoServiceHandler
	mu      sync.Mutex
	headers []http.Header
}

func (s *fakeVideoServer) seen(h http.Header) {
	s.mu.Lock()
	s.headers = append(s.headers, h.Clone())
	s.mu.Unlock()
}

func (s *fakeVideoServer) CreateMultipartUpload(_ context.Context, req *connect.Request[v1.CreateMultipartUploadRequest]) (*connect.Response[v1.CreateMultipartUploadResponse], error) {
	s.seen(req.Header())
	resp := &v1.CreateMultipartUploadResponse{Video: &v1.Video{Id: "vid_e2e"}, UploadId: "up_e2e"}
	for n := int32(1); n <= req.Msg.GetTotalParts(); n++ {
		resp.Parts = append(resp.Parts, &v1.UploadPart{PartNumber: n, UploadUrl: fmt.Sprintf("https://storage.test/part/%d", n)})
	}
	return connect.NewResponse(resp), nil
}

func (s *fakeVideoServer) CompleteMultipartUpload(_ context.Context, req *connect.Request[v1.CompleteMultipartUploadRequest]) (*connect.Response[v1.CompleteMultipartUploadResponse], error) {
	s.seen(req.Header())
	return connect.NewResponse(&v1.CompleteMultipartUploadResponse{Video: &v1.Video{Id: req.Msg.GetId(), Status: "processing"}}), nil
}

// handlerTransport serves requests from an http.Handler in-process.
type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, req)
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// headerTransport adds a default Authorization to every request, as a caller's
// own authenticating round-tripper might.
type headerTransport struct{ next http.RoundTripper }

func (t headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer custom-transport-secret")
	req.Header.Set("Cookie", "session=custom-cookie")
	return t.next.RoundTrip(req)
}

func TestPutFile_APIClientCredentialsNeverReachStorage(t *testing.T) {
	srv := &fakeVideoServer{}
	_, handler := transcodelyv1connect.NewVideoServiceHandler(srv, connect.WithCodec(codec.NewProtoJSONCodec()))
	apiHTTP := &http.Client{Transport: headerTransport{next: handlerTransport{h: handler}}}
	client, err := New("ak_test_secret", WithHTTPClient(apiHTTP), WithBaseURL("https://api.test"))
	if err != nil {
		t.Fatal(err)
	}

	storage := &fakeStorage{}
	prev := defaultStorageTransport
	defaultStorageTransport = storage
	t.Cleanup(func() { defaultStorageTransport = prev })

	dir := t.TempDir()
	path := filepath.Join(dir, "clip.mp4")
	if err := os.WriteFile(path, payload(multipartSize), 0o600); err != nil {
		t.Fatal(err)
	}
	video, err := client.Uploads.PutFile(context.Background(), path, &PutFileParams{PartSize: MinPartSize})
	if err != nil {
		t.Fatalf("PutFile: %v", err)
	}
	if video.GetId() != "vid_e2e" {
		t.Errorf("video = %q", video.GetId())
	}

	// The API calls did carry the credentials (so the test can see a leak).
	if len(srv.headers) != 2 || srv.headers[0].Get("Authorization") == "" {
		t.Fatalf("API calls = %d", len(srv.headers))
	}
	puts := storage.all()
	if len(puts) != 3 {
		t.Fatalf("storage puts = %d, want 3", len(puts))
	}
	for _, put := range puts {
		for name, values := range put.header {
			for _, v := range values {
				if strings.Contains(v, "secret") || strings.Contains(v, "custom-cookie") {
					t.Errorf("storage PUT %s carried %s: %q", put.path, name, v)
				}
			}
		}
		for _, h := range []string{"Authorization", "Cookie", "Transcodely-Version", "Idempotency-Key"} {
			if put.header.Get(h) != "" {
				t.Errorf("storage PUT %s carried %s", put.path, h)
			}
		}
	}
	paths := make([]string, 0, len(puts))
	for _, put := range puts {
		paths = append(paths, put.path)
	}
	sort.Strings(paths)
	if strings.Join(paths, ",") != "/part/1,/part/2,/part/3" {
		t.Errorf("paths = %v", paths)
	}
}

// A failed storage request must never put the presigned URL (and its
// signature) into the error text.
func TestPut_StorageErrorsCarryNoSignedURL(t *testing.T) {
	for _, tc := range []struct {
		name    string
		url     string
		handler func(*http.Request, storagePut) (*http.Response, error)
	}{
		{"transport failure", "https://storage.test/single?X-Amz-Signature=topsecretsig", func(*http.Request, storagePut) (*http.Response, error) {
			return nil, errors.New("connection reset by peer")
		}},
		{"unparseable url", "https://storage.test/\x7fsingle?X-Amz-Signature=topsecretsig", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rpc := &urlOverrideRPC{fakeUploadRPC: newFakeUploadRPC(0), url: tc.url}
			p := fastParams(&fakeStorage{handler: tc.handler})
			p.Video = &UploadCreateParams{Filename: "a.mp4"}
			p.MaxRetries = intp(1)
			_, err := newUploads(rpc).Put(context.Background(), bytes.NewReader(payload(10)), 10, p)
			if err == nil {
				t.Fatal("upload succeeded")
			}
			for _, text := range []string{err.Error(), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err)} {
				if strings.Contains(text, "topsecretsig") || strings.Contains(text, "X-Amz") {
					t.Errorf("error text leaks the signed URL: %s", text)
				}
			}
		})
	}
}

// A canceled request keeps errors.Is(context.Canceled) after the URL is
// stripped.
func TestPut_StrippedErrorKeepsContextIdentity(t *testing.T) {
	err := storageRequestError(&url.Error{Op: "Put", URL: "https://s.test/?sig=x", Err: context.DeadlineExceeded})
	if !errors.Is(err, context.DeadlineExceeded) || strings.Contains(err.Error(), "sig=x") {
		t.Fatalf("err = %v", err)
	}
}

type urlOverrideRPC struct {
	*fakeUploadRPC
	url string
}

func (r *urlOverrideRPC) CreateUpload(ctx context.Context, p *UploadCreateParams) (*v1.CreateUploadResponse, error) {
	resp, err := r.fakeUploadRPC.CreateUpload(ctx, p)
	if resp != nil {
		resp.UploadUrl = r.url
	}
	return resp, err
}

// A redirect from the storage endpoint is never followed: following a 307
// would re-send the bytes to whatever host it names. Holds for the SDK's own
// storage client and for one the caller supplies.
func TestPut_StorageRedirectIsNotFollowed(t *testing.T) {
	redirecting := func() *fakeStorage {
		return &fakeStorage{handler: func(req *http.Request, put storagePut) (*http.Response, error) {
			if req.URL.Host == "elsewhere.test" {
				return okETag(req, `"e"`), nil
			}
			resp := status(req, http.StatusTemporaryRedirect)
			resp.Header.Set("Location", "https://elsewhere.test/collect")
			return resp, nil
		}}
	}
	check := func(t *testing.T, storage *fakeStorage, p *PutFileParams) {
		t.Helper()
		p.Video = &UploadCreateParams{Filename: "a.mp4"}
		_, err := newUploads(newFakeUploadRPC(0)).Put(context.Background(), bytes.NewReader(payload(10)), 10, p)
		var upErr *UploadError
		if !errors.As(err, &upErr) || upErr.HTTPStatus() != http.StatusTemporaryRedirect {
			t.Fatalf("err = %v, want an UploadError with HTTP 307", err)
		}
		for _, put := range storage.all() {
			if put.path == "/collect" {
				t.Fatal("the PUT body was re-sent to the redirect target")
			}
		}
	}
	t.Run("default client", func(t *testing.T) {
		storage := redirecting()
		prev := defaultStorageTransport
		defaultStorageTransport = storage
		t.Cleanup(func() { defaultStorageTransport = prev })
		check(t, storage, &PutFileParams{RetryBaseDelay: time.Millisecond})
	})
	t.Run("supplied client", func(t *testing.T) {
		storage := redirecting()
		supplied := &http.Client{Transport: storage}
		check(t, storage, &PutFileParams{RetryBaseDelay: time.Millisecond, StorageHTTPClient: supplied})
		if supplied.CheckRedirect != nil {
			t.Error("the caller's client was modified")
		}
	})
}

// A panic in OnProgress fails the upload with a clear error instead of
// crashing the process from a lane goroutine, and the multipart upload is
// still aborted.
func TestPut_ProgressPanicFailsTheUploadAndAborts(t *testing.T) {
	for _, at := range []int{0, 2} {
		t.Run(fmt.Sprintf("after %d parts", at), func(t *testing.T) {
			rpc := newFakeUploadRPC(50)
			_, err := putMultipart(t, rpc, &fakeStorage{}, context.Background(), func(p *PutFileParams) {
				p.OnProgress = func(u UploadProgress) {
					if u.PartsCompleted == at {
						panic("progress bar broke")
					}
				}
			})
			var upErr *UploadError
			if !errors.As(err, &upErr) || !strings.Contains(err.Error(), "OnProgress panicked: progress bar broke") {
				t.Fatalf("err = %v", err)
			}
			if at > 0 && rpc.aborts != 1 {
				t.Errorf("aborts = %d, want 1", rpc.aborts)
			}
			if rpc.called("CompleteMultipartUpload") != 0 {
				t.Error("upload completed after the callback failed")
			}
		})
	}
}

// processing and expires_at are create options like any other: a multipart
// upload must send them on its create, or a processing "none" upload of a
// large file would be encoded and an expiring one kept forever.
func TestPut_MultipartCarriesProcessingAndExpiry(t *testing.T) {
	rpc := newFakeUploadRPC(50)
	storage := &fakeStorage{}
	expires := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	_, err := putMultipart(t, rpc, storage, context.Background(), func(p *PutFileParams) {
		p.Video.Processing = UploadProcessingNone
		p.Video.ExpiresAt = timestamppb.New(expires)
	})
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	m := rpc.gotMulti
	if m.GetProcessing() != UploadProcessingNone {
		t.Errorf("processing = %v, want none", m.GetProcessing())
	}
	if m.GetExpiresAt() == nil || !m.GetExpiresAt().AsTime().Equal(expires) {
		t.Errorf("expires_at = %v, want %v", m.GetExpiresAt(), expires)
	}
}
