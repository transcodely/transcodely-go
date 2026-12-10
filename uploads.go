package transcodely

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
)

const (
	// MinPartSize is the smallest part the storage endpoint accepts, except
	// for the final part (5 MiB).
	MinPartSize int64 = 5 * 1024 * 1024
	// DefaultPartSize is the part size used when PutFileParams.PartSize is 0
	// (25 MiB, the API default).
	DefaultPartSize int64 = 25 * 1024 * 1024
	// MaxParts is the ceiling on parts per multipart upload.
	MaxParts = 10_000
	// MaxUploadSizeBytes is the platform upload ceiling enforced by the API
	// (5 GB).
	MaxUploadSizeBytes int64 = 5_368_709_120
	// MaxFilenameLength is the most characters a filename may have.
	MaxFilenameLength = 255
	// DefaultUploadConcurrency is the number of parts in flight when
	// PutFileParams.Concurrency is 0.
	DefaultUploadConcurrency = 4
	// DefaultUploadMaxRetries is the number of retries per part, after the
	// first attempt, when PutFileParams.MaxRetries is nil.
	DefaultUploadMaxRetries = 4
	// DefaultUploadRetryBaseDelay is the first backoff step when
	// PutFileParams.RetryBaseDelay is 0. It doubles per retry, jittered, and
	// is capped at 10 seconds.
	DefaultUploadRetryBaseDelay = 500 * time.Millisecond
	// DefaultUploadPartTimeout is how long one part PUT may take when
	// PutFileParams.PartTimeout is 0.
	DefaultUploadPartTimeout = 5 * time.Minute

	maxUploadRetryDelay = 10 * time.Second
	// Part numbers the API accepts in one GetUploadPartUrls call.
	partURLBatchSize = 100
	// How long the abort of a failed multipart upload may take. It runs on a
	// context detached from the caller's, so a canceled upload is still
	// cleaned up.
	abortTimeout = 30 * time.Second
)

// defaultStorageTransport carries the presigned storage PUTs when
// PutFileParams.StorageHTTPClient is nil. Tests swap it for a fake.
var defaultStorageTransport http.RoundTripper = http.DefaultTransport

// UploadError is returned by [Uploads.PutFile] and [Uploads.Put] when the
// byte transfer itself fails: the source is empty, over the 5 GB ceiling or
// changed size while it was read, the filename is missing or too long, or the
// storage endpoint refused a part after every retry. HTTPStatus() is the
// storage endpoint's answer when it gave one. Refusals from the API itself
// (billing, validation, permissions) keep their own error types.
//
// When the caller's context ends the upload, the error is an *UploadError
// that unwraps to context.Canceled or context.DeadlineExceeded.
type UploadError struct{ baseError }

func newUploadError(status int, cause error, format string, args ...any) *UploadError {
	return &UploadError{baseError{msg: fmt.Sprintf(format, args...), httpCode: status, cause: cause}}
}

// UploadProgress is a progress snapshot, reported once before the first part
// and once after each part lands (per part, not per byte).
type UploadProgress struct {
	UploadedBytes  int64
	TotalBytes     int64
	PartsCompleted int
	TotalParts     int
	// Percent is 0 to 100, rounded.
	Percent int
}

// PutFileParams configures [Uploads.PutFile] and [Uploads.Put]. Every field
// is optional; the zero value uploads with the defaults.
type PutFileParams struct {
	// Video carries the fields of the create call: AppId, Title,
	// Description, Tags, Visibility, Preset, AutoCaptions, AutoInsights,
	// Highlights, SourcePinned and the rest. They are sent unchanged on
	// either the single or the multipart create. Filename and ContentType are
	// used when set (Filename is required for [Uploads.Put]); otherwise the
	// filename comes from the path and the content type from its extension.
	// SizeBytes is always set by the SDK. AutoInsights and Highlights are
	// billed, and a pinned source is billed as hosted storage; see the
	// pricing page.
	Video *UploadCreateParams

	// PartSize is the bytes per part; up to Concurrency parts are held in
	// memory at once. It is raised to at least 5 MiB, and
	// further if 10,000 parts would not cover the file. 0 means 25 MiB. A
	// file that fits in one part is sent as a single PUT.
	PartSize int64
	// Concurrency is the number of parts in flight at once. 0 means 4.
	Concurrency int
	// MaxRetries is the number of retries per part after the first attempt.
	// nil means 4; 0 disables retries. Network failures, 5xx, 408 and 429
	// are retried; an expired part URL (403) is re-signed and retried on the
	// multipart path. This is separate from the client's WithMaxRetries,
	// which governs the API calls.
	MaxRetries *int
	// RetryBaseDelay is the first backoff step. 0 means 500 ms.
	RetryBaseDelay time.Duration
	// PartTimeout bounds one part PUT. 0 means 5 minutes.
	PartTimeout time.Duration

	// OnProgress, when set, is called with an [UploadProgress] before the
	// first part and after each part lands. Calls never overlap, but may come
	// from different goroutines. A panic in it fails the upload with an
	// *UploadError (a multipart upload is aborted) instead of crashing the
	// process.
	OnProgress func(UploadProgress)

	// StorageHTTPClient sends the presigned storage PUTs. nil means a plain
	// client of the SDK's own. The client given to WithHTTPClient is never
	// used for storage, so credentials it adds to requests cannot reach the
	// storage host. A client set here must not add any either. Redirects
	// are never followed, whatever the client's own CheckRedirect says.
	StorageHTTPClient *http.Client
}

// uploadRPC is the subset of [Videos] the uploader drives.
type uploadRPC interface {
	CreateUpload(ctx context.Context, params *UploadCreateParams) (*v1.CreateUploadResponse, error)
	CompleteUpload(ctx context.Context, params *UploadCompleteParams) (*Video, error)
	CreateMultipartUpload(ctx context.Context, params *MultipartCreateParams) (*v1.CreateMultipartUploadResponse, error)
	GetUploadPartURLs(ctx context.Context, params *MultipartPartURLsParams) (*v1.GetUploadPartUrlsResponse, error)
	CompleteMultipartUpload(ctx context.Context, params *MultipartCompleteParams) (*Video, error)
	AbortMultipartUpload(ctx context.Context, params *MultipartAbortParams) error
}

// Uploads pushes local files to Transcodely hosting in one call. Reach it via
// client.Uploads.
//
// The API hands out presigned storage URLs but never touches the bytes, so an
// upload is three steps: open an upload, PUT the bytes, tell the API they
// landed. PutFile does all three. A file that fits in one part goes up as a
// single PUT; anything larger uses a multipart upload with several parts in
// flight, per-part retries with jittered backoff, re-signing of an expired
// part URL, and a server-side abort if the upload cannot finish.
//
// Memory: each part is held in memory while it is sent, so a multipart upload
// uses about Concurrency × PartSize (4 × 25 MiB = 100 MiB by default), and a
// single PUT reads the whole file (at most PartSize) into memory.
//
// Retries: a part is tried up to MaxRetries+1 times. Network errors, 5xx, 408
// and 429 are retried, and a 403 on the multipart path is re-signed and
// retried; anything else fails the part at once. The wait before retry k
// (from 0) is RetryBaseDelay × 2^k, scaled by a random 0.5 to 1, capped at
// 10 s; a Retry-After header from the storage endpoint is not honoured. Each
// attempt is bounded by PartTimeout, so with the defaults one part gives up
// after at most 5 × 5 min plus about 7.5 s of backoff. Cancel ctx for a
// tighter bound on the whole upload.
type Uploads struct {
	rpc uploadRPC
}

func newUploads(rpc uploadRPC) *Uploads { return &Uploads{rpc: rpc} }

// PutFile uploads the file at path and returns the hosted video it created.
// The transcode starts as soon as the upload completes, so the video is
// already processing; wait for it with [Videos.WaitUntilReady]. With
// Video.Processing set to UploadProcessingNone nothing is encoded and the video is
// returned in status "uploaded", ready to be a job's input; its source is
// deleted after the platform's default source retention (currently at most 7
// days) unless Video.SourcePinned is set, which is billed as retained storage.
//
// Cancel ctx to stop the upload: parts in flight are canceled, and a
// multipart upload is aborted server-side once every part has settled.
func (u *Uploads) PutFile(ctx context.Context, path string, params *PutFileParams) (*Video, error) {
	if params == nil {
		params = &PutFileParams{}
	}
	if err := validatePutFileParams(params); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, newUploadError(0, nil, "%s is not a regular file", path)
	}
	name := params.Video.GetFilename()
	if name == "" {
		name = filepath.Base(path)
	}
	src := &uploadSource{r: f, total: info.Size(), label: path}
	return u.put(ctx, src, name, params)
}

// Put uploads size bytes read from r and returns the hosted video it
// created. params.Video.Filename is required, because the API needs it
// before the first byte moves. r is read once, in order, and is not closed;
// reading more or fewer than size bytes fails the upload.
func (u *Uploads) Put(ctx context.Context, r io.Reader, size int64, params *PutFileParams) (*Video, error) {
	if params == nil {
		params = &PutFileParams{}
	}
	if size < 0 {
		return nil, fmt.Errorf("transcodely: size must be 0 or more, got %d", size)
	}
	if err := validatePutFileParams(params); err != nil {
		return nil, err
	}
	if r == nil {
		return nil, errors.New("transcodely: Put needs a reader")
	}
	src := &uploadSource{r: r, total: size, label: "the reader", checkOverrun: true}
	return u.put(ctx, src, params.Video.GetFilename(), params)
}

func validatePutFileParams(p *PutFileParams) error {
	switch {
	case p.PartSize < 0:
		return fmt.Errorf("transcodely: PartSize must be 0 or more, got %d", p.PartSize)
	case p.Concurrency < 0:
		return fmt.Errorf("transcodely: Concurrency must be 0 or more, got %d", p.Concurrency)
	case p.MaxRetries != nil && *p.MaxRetries < 0:
		return fmt.Errorf("transcodely: MaxRetries must be 0 or more, got %d", *p.MaxRetries)
	case p.RetryBaseDelay < 0:
		return fmt.Errorf("transcodely: RetryBaseDelay must be 0 or more, got %s", p.RetryBaseDelay)
	case p.PartTimeout < 0:
		return fmt.Errorf("transcodely: PartTimeout must be 0 or more, got %s", p.PartTimeout)
	}
	return nil
}

// CalculatePartSize returns the part size for a file of fileSize bytes: the
// requested size (DefaultPartSize when 0), never below MinPartSize, and
// raised as far as it takes to stay within MaxParts.
func CalculatePartSize(fileSize, requested int64) int64 {
	if requested <= 0 {
		requested = DefaultPartSize
	}
	size := max(requested, MinPartSize)
	return max(size, ceilDiv(fileSize, MaxParts))
}

// CalculateTotalParts returns the number of parts a file of fileSize bytes
// splits into at partSize (at least 1).
func CalculateTotalParts(fileSize, partSize int64) int {
	return int(max(1, ceilDiv(fileSize, partSize)))
}

func ceilDiv(a, b int64) int64 { return (a + b - 1) / b }

var uploadContentTypes = map[string]string{
	"mp4":  "video/mp4",
	"m4v":  "video/x-m4v",
	"mov":  "video/quicktime",
	"mkv":  "video/x-matroska",
	"webm": "video/webm",
	"avi":  "video/x-msvideo",
	"wmv":  "video/x-ms-wmv",
	"flv":  "video/x-flv",
	"mpg":  "video/mpeg",
	"mpeg": "video/mpeg",
	"ts":   "video/mp2t",
	"m2ts": "video/mp2t",
	"3gp":  "video/3gpp",
	"ogv":  "video/ogg",
}

// ContentTypeForFilename returns a best-effort MIME type from a filename's
// extension, or application/octet-stream.
func ContentTypeForFilename(filename string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filename)), ".")
	if ct, ok := uploadContentTypes[ext]; ok {
		return ct
	}
	return "application/octet-stream"
}

// isRetryableStorageStatus: 5xx, 429 and 408 are worth another try. A 403 is
// too, but only on the multipart path, where it means the part URL expired
// and can be re-signed; the single PUT has no re-signer.
func isRetryableStorageStatus(status int, canResign bool) bool {
	if status == http.StatusForbidden {
		return canResign
	}
	return status >= 500 || status == http.StatusTooManyRequests || status == http.StatusRequestTimeout
}

// ---------------------------------------------------------------------------
// Source
// ---------------------------------------------------------------------------

// uploadSource hands out the source's bytes in order. Not safe for concurrent
// use: callers serialize.
type uploadSource struct {
	r            io.Reader
	total        int64
	label        string
	checkOverrun bool
	consumed     int64
	cursor       int
}

func (s *uploadSource) pull(want int64) ([]byte, error) {
	buf := make([]byte, want)
	n, err := io.ReadFull(s.r, buf)
	s.consumed += int64(n)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, newUploadError(0, err, "reading %s: %v", s.label, err)
	}
	return buf[:n], nil
}

func (s *uploadSource) sizeError() error {
	return newUploadError(0, nil,
		"%s produced %d bytes but its size was %d when the upload was opened; it changed while being uploaded",
		s.label, s.consumed, s.total)
}

func (s *uploadSource) assertNoOverrun() error {
	if !s.checkOverrun {
		return nil
	}
	extra, err := s.pull(1)
	if err != nil {
		return err
	}
	if len(extra) > 0 {
		return s.sizeError()
	}
	return nil
}

func (s *uploadSource) readAll() ([]byte, error) {
	body, err := s.pull(s.total)
	if err != nil {
		return nil, err
	}
	if int64(len(body)) != s.total {
		return nil, s.sizeError()
	}
	if err := s.assertNoOverrun(); err != nil {
		return nil, err
	}
	return body, nil
}

// nextPart returns the next part's number and bytes, or 0 when every part has
// been handed out.
func (s *uploadSource) nextPart(partSize int64, totalParts int) (int, []byte, error) {
	if s.cursor >= totalParts {
		return 0, nil, s.assertNoOverrun()
	}
	s.cursor++
	n := s.cursor
	want := min(partSize, s.total-int64(n-1)*partSize)
	body, err := s.pull(want)
	if err != nil {
		return 0, nil, err
	}
	if int64(len(body)) != want {
		return 0, nil, s.sizeError()
	}
	return n, body, nil
}

// ---------------------------------------------------------------------------
// Presigned part URLs
// ---------------------------------------------------------------------------

// partURLs lazily resolves presigned part URLs, fetching misses in batches of
// up to 100. Lazy because the URLs expire, and a large upload can outlive a
// batch signed at the start. Safe for concurrent use; misses are fetched one
// batch at a time.
type partURLs struct {
	total   int
	fetch   func(ctx context.Context, numbers []int32) ([]*UploadPart, error)
	mu      sync.Mutex
	fetchMu sync.Mutex
	cache   map[int]string
}

func newPartURLs(total int, fetch func(ctx context.Context, numbers []int32) ([]*UploadPart, error)) *partURLs {
	return &partURLs{total: total, fetch: fetch, cache: map[int]string{}}
}

func (p *partURLs) seed(parts []*UploadPart) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, part := range parts {
		if part.GetUploadUrl() != "" {
			p.cache[int(part.GetPartNumber())] = part.GetUploadUrl()
		}
	}
}

func (p *partURLs) invalidate(n int) {
	p.mu.Lock()
	delete(p.cache, n)
	p.mu.Unlock()
}

func (p *partURLs) cached(n int) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	u, ok := p.cache[n]
	return u, ok
}

func (p *partURLs) get(ctx context.Context, n int) (string, error) {
	if u, ok := p.cached(n); ok {
		return u, nil
	}
	p.fetchMu.Lock()
	defer p.fetchMu.Unlock()
	if u, ok := p.cached(n); ok {
		return u, nil
	}
	p.mu.Lock()
	var window []int32
	for i := n; i <= p.total && len(window) < partURLBatchSize; i++ {
		if _, ok := p.cache[i]; !ok {
			window = append(window, int32(i))
		}
	}
	p.mu.Unlock()
	parts, err := p.fetch(ctx, window)
	if err != nil {
		return "", err
	}
	p.seed(parts)
	if u, ok := p.cached(n); ok {
		return u, nil
	}
	return "", newUploadError(0, nil, "no presigned URL returned for part %d", n)
}

// ---------------------------------------------------------------------------
// The uploader
// ---------------------------------------------------------------------------

type retryPolicy struct {
	maxRetries int
	baseDelay  time.Duration
	timeout    time.Duration
	storage    *http.Client
}

func (u *Uploads) put(ctx context.Context, src *uploadSource, filename string, p *PutFileParams) (*Video, error) {
	if filename == "" {
		return nil, newUploadError(0, nil, "a filename is required: set params.Video.Filename")
	}
	if n := utf8.RuneCountInString(filename); n > MaxFilenameLength {
		return nil, newUploadError(0, nil, "filename is %d characters; the API accepts at most %d", n, MaxFilenameLength)
	}
	total := src.total
	if total <= 0 {
		return nil, newUploadError(0, nil, "refusing to upload an empty file (0 bytes)")
	}
	if total > MaxUploadSizeBytes {
		return nil, newUploadError(0, nil, "file is %d bytes, over the 5 GB platform upload ceiling", total)
	}

	partSize := CalculatePartSize(total, p.PartSize)
	totalParts := CalculateTotalParts(total, partSize)
	report := progressReporter(p.OnProgress, total, totalParts)
	if err := report(0, 0); err != nil {
		return nil, err
	}

	meta := &UploadCreateParams{}
	if p.Video != nil {
		meta = proto.Clone(p.Video).(*UploadCreateParams)
	}
	meta.Filename = filename
	if meta.ContentType == "" {
		meta.ContentType = ContentTypeForFilename(filename)
	}
	meta.SizeBytes = total

	policy := retryPolicy{
		maxRetries: DefaultUploadMaxRetries,
		baseDelay:  p.RetryBaseDelay,
		timeout:    p.PartTimeout,
		storage:    p.StorageHTTPClient,
	}
	if p.MaxRetries != nil {
		policy.maxRetries = *p.MaxRetries
	}
	if policy.baseDelay == 0 {
		policy.baseDelay = DefaultUploadRetryBaseDelay
	}
	if policy.timeout == 0 {
		policy.timeout = DefaultUploadPartTimeout
	}
	// A presigned URL answers itself: never follow a redirect, which would
	// re-send the bytes to whatever host it names. A caller's client is
	// shallow-copied so their own CheckRedirect is left alone.
	if policy.storage == nil {
		policy.storage = &http.Client{Transport: defaultStorageTransport}
	} else {
		c := *policy.storage
		policy.storage = &c
	}
	policy.storage.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	if totalParts == 1 {
		return u.single(ctx, src, meta, policy, report)
	}
	concurrency := p.Concurrency
	if concurrency == 0 {
		concurrency = DefaultUploadConcurrency
	}
	return u.multipart(ctx, src, meta, partSize, totalParts, concurrency, policy, report)
}

func (u *Uploads) single(ctx context.Context, src *uploadSource, meta *UploadCreateParams, policy retryPolicy, report func(int64, int) error) (*Video, error) {
	body, err := src.readAll()
	if err != nil {
		return nil, err
	}
	created, err := u.rpc.CreateUpload(ctx, meta)
	if err != nil {
		return nil, err
	}
	videoID := created.GetVideo().GetId()
	if videoID == "" {
		return nil, newUploadError(0, nil, "CreateUpload returned no video")
	}
	uploadURL := created.GetUploadUrl()
	if _, err := attemptPart(ctx, 1, func(context.Context) (string, error) { return uploadURL, nil }, nil, body, meta.ContentType, policy); err != nil {
		return nil, canceledOr(ctx, err)
	}
	if err := report(src.total, 1); err != nil {
		return nil, err
	}
	video, err := u.rpc.CompleteUpload(ctx, &UploadCompleteParams{Id: videoID})
	if err != nil {
		return nil, err
	}
	if video == nil {
		return nil, newUploadError(0, nil, "CompleteUpload returned no video")
	}
	return video, nil
}

func (u *Uploads) multipart(ctx context.Context, src *uploadSource, meta *UploadCreateParams, partSize int64, totalParts, concurrency int, policy retryPolicy, report func(int64, int) error) (*Video, error) {
	req := &MultipartCreateParams{}
	copySharedFields(req, meta)
	req.TotalParts = int32(totalParts)
	req.PartSizeBytes = proto.Int64(partSize)

	started, err := u.rpc.CreateMultipartUpload(ctx, req)
	if err != nil {
		return nil, err
	}
	videoID, uploadID := started.GetVideo().GetId(), started.GetUploadId()
	if videoID == "" || uploadID == "" {
		return nil, newUploadError(0, nil, "CreateMultipartUpload returned no video or upload id")
	}

	video, err := u.uploadAndComplete(ctx, src, started, meta.ContentType, partSize, totalParts, concurrency, policy, report)
	if err != nil {
		// An incomplete multipart upload holds storage until something aborts
		// it, so always try, on a context the caller's cancellation does not
		// reach. The complete call is covered too: a refusal there would
		// otherwise strand the upload. The original failure is the one
		// reported.
		abortCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), abortTimeout)
		_ = u.rpc.AbortMultipartUpload(abortCtx, &MultipartAbortParams{Id: videoID, UploadId: uploadID})
		cancel()
		return nil, err
	}
	return video, nil
}

func (u *Uploads) uploadAndComplete(ctx context.Context, src *uploadSource, started *v1.CreateMultipartUploadResponse, contentType string, partSize int64, totalParts, concurrency int, policy retryPolicy, report func(int64, int) error) (*Video, error) {
	videoID, uploadID := started.GetVideo().GetId(), started.GetUploadId()
	urls := newPartURLs(totalParts, func(ctx context.Context, numbers []int32) ([]*UploadPart, error) {
		resp, err := u.rpc.GetUploadPartURLs(ctx, &MultipartPartURLsParams{Id: videoID, UploadId: uploadID, PartNumbers: numbers})
		if err != nil {
			return nil, err
		}
		return resp.GetParts(), nil
	})
	urls.seed(started.GetParts())

	// The first lane that fails cancels laneCtx, so the others stop taking
	// new parts, cut their backoff short and cancel their PUTs in flight.
	laneCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		sourceMu sync.Mutex
		stateMu  sync.Mutex
		etags    = make(map[int]string, totalParts)
		uploaded int64
		firstErr error
		errOnce  sync.Once
		wg       sync.WaitGroup
	)
	fail := func(err error) {
		errOnce.Do(func() { firstErr = err })
		cancel()
	}
	lane := func() {
		defer wg.Done()
		for laneCtx.Err() == nil {
			sourceMu.Lock()
			n, body, err := src.nextPart(partSize, totalParts)
			sourceMu.Unlock()
			if err != nil {
				fail(err)
				return
			}
			if n == 0 {
				return
			}
			etag, err := attemptPart(laneCtx, n,
				func(ctx context.Context) (string, error) { return urls.get(ctx, n) },
				func() { urls.invalidate(n) },
				body, contentType, policy)
			if err != nil {
				fail(err)
				return
			}
			stateMu.Lock()
			etags[n] = etag
			uploaded += int64(len(body))
			err = report(uploaded, len(etags))
			stateMu.Unlock()
			if err != nil {
				fail(err)
				return
			}
		}
	}

	lanes := max(1, min(concurrency, totalParts))
	wg.Add(lanes)
	for range lanes {
		go lane()
	}
	// Wait for every lane, not just the first failure: aborting while another
	// part is still in flight could let it land after the abort and recreate
	// the upload the abort exists to remove.
	wg.Wait()

	if err := ctx.Err(); err != nil {
		return nil, canceledOr(ctx, err)
	}
	if firstErr != nil {
		return nil, firstErr
	}
	if len(etags) != totalParts {
		return nil, newUploadError(0, nil, "uploaded %d of %d parts", len(etags), totalParts)
	}

	numbers := make([]int, 0, len(etags))
	for n := range etags {
		numbers = append(numbers, n)
	}
	sort.Ints(numbers)
	parts := make([]*CompletedPart, 0, len(numbers))
	for _, n := range numbers {
		parts = append(parts, &CompletedPart{PartNumber: int32(n), Etag: etags[n]})
	}
	video, err := u.rpc.CompleteMultipartUpload(ctx, &MultipartCompleteParams{Id: videoID, UploadId: uploadID, Parts: parts})
	if err != nil {
		return nil, err
	}
	if video == nil {
		return nil, newUploadError(0, nil, "CompleteMultipartUpload returned no video")
	}
	return video, nil
}

// canceledOr turns any failure that happened because the caller's context
// ended into an *UploadError that unwraps to the context's error.
func canceledOr(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return newUploadError(0, ctxErr, "upload stopped: %v", ctxErr)
	}
	return err
}

// attemptPart PUTs one part (or the whole file) with retries and returns its
// ETag. invalidate is what makes a 403 retryable: it is passed on the
// multipart path, where the URL can be re-signed, and nil for the single PUT.
func attemptPart(ctx context.Context, partNumber int, partURL func(context.Context) (string, error), invalidate func(), body []byte, contentType string, policy retryPolicy) (string, error) {
	var last error
	for attempt := 0; attempt <= policy.maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		target, err := partURL(ctx)
		if err != nil {
			// An API refusal; the client already retried it.
			return "", err
		}
		etag, err := putBytes(ctx, policy, target, body, contentType)
		if err == nil {
			return etag, nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", ctxErr
		}
		last = err
		retryable := true
		var upErr *UploadError
		if errors.As(err, &upErr) {
			status := upErr.HTTPStatus()
			if status == http.StatusForbidden && invalidate != nil {
				invalidate()
			}
			// An UploadError without a status is a local fault (a missing
			// ETag): sending the same bytes again cannot fix it.
			retryable = status != 0 && isRetryableStorageStatus(status, invalidate != nil)
		}
		if !retryable || attempt == policy.maxRetries {
			break
		}
		delay := time.Duration(float64(policy.baseDelay) * float64(int64(1)<<min(attempt, 30)) * (0.5 + rand.Float64()*0.5))
		timer := time.NewTimer(min(delay, maxUploadRetryDelay))
		select {
		case <-ctx.Done():
			timer.Stop()
			return "", ctx.Err()
		case <-timer.C:
		}
	}
	status := 0
	var upErr *UploadError
	if errors.As(last, &upErr) {
		status = upErr.HTTPStatus()
	}
	return "", newUploadError(status, last, "part %d failed to upload: %v", partNumber, last)
}

// putBytes PUTs one body to a presigned URL and returns the ETag with its
// quotes stripped.
func putBytes(ctx context.Context, policy retryPolicy, target string, body []byte, contentType string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, policy.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target, bytes.NewReader(body))
	if err != nil {
		err = storageRequestError(err)
		return "", newUploadError(0, err, "invalid presigned URL: %v", err)
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := policy.storage.Do(req)
	if err != nil {
		return "", storageRequestError(err)
	}
	defer resp.Body.Close()
	// Drain (bounded) so the connection can be reused.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		if resp.StatusCode == http.StatusForbidden {
			return "", newUploadError(resp.StatusCode, nil,
				"the storage endpoint rejected the upload URL (HTTP 403): it has expired, or the file changed size after the upload was opened")
		}
		return "", newUploadError(resp.StatusCode, nil, "presigned PUT failed with HTTP %d", resp.StatusCode)
	}
	etag := resp.Header.Get("ETag")
	if etag == "" {
		// No status on purpose: the transfer succeeded, so this is not
		// retryable; sending the bytes again would get the same answer.
		return "", newUploadError(0, nil,
			"the storage endpoint accepted the part (HTTP %d) but returned no ETag header; the upload cannot be completed without it",
			resp.StatusCode)
	}
	return strings.ReplaceAll(etag, `"`, ""), nil
}

// progressReporter wraps OnProgress so a panic in it becomes an error that
// fails the upload, rather than crashing the process from a lane goroutine.
func progressReporter(onProgress func(UploadProgress), total int64, totalParts int) func(int64, int) error {
	if onProgress == nil {
		return func(int64, int) error { return nil }
	}
	return func(uploaded int64, parts int) (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = newUploadError(0, nil, "OnProgress panicked: %v", r)
			}
		}()
		onProgress(UploadProgress{
			UploadedBytes:  uploaded,
			TotalBytes:     total,
			PartsCompleted: parts,
			TotalParts:     totalParts,
			Percent:        int((uploaded*100 + total/2) / total),
		})
		return nil
	}
}

// copySharedFields copies every populated field of src onto the field of the
// same name, kind and cardinality in dst. It carries the create options of a
// single upload (UploadCreateParams) onto a multipart create, which declares
// the same fields under other numbers.
func copySharedFields(dst, src proto.Message) {
	s := proto.Clone(src).ProtoReflect()
	d := dst.ProtoReflect()
	fields := d.Descriptor().Fields()
	s.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		df := fields.ByName(fd.Name())
		if df == nil || !sameFieldShape(fd, df) {
			return true
		}
		d.Set(df, v)
		return true
	})
}

func sameFieldShape(a, b protoreflect.FieldDescriptor) bool {
	if a.Kind() != b.Kind() || a.Cardinality() != b.Cardinality() || a.IsMap() != b.IsMap() || a.HasPresence() != b.HasPresence() {
		return false
	}
	if a.Message() != nil && (b.Message() == nil || a.Message().FullName() != b.Message().FullName()) {
		return false
	}
	if a.Enum() != nil && (b.Enum() == nil || a.Enum().FullName() != b.Enum().FullName()) {
		return false
	}
	return true
}

// storageRequestError strips the *url.Error wrapper net/http puts around a
// failed request, whose text carries the full presigned URL (signature
// included). What is left keeps its identity, so errors.Is still finds
// context.Canceled or context.DeadlineExceeded.
func storageRequestError(err error) error {
	for {
		var urlErr *url.Error
		if !errors.As(err, &urlErr) || urlErr.Err == nil {
			return err
		}
		err = urlErr.Err
	}
}
