package transcodely

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// Imports is the Stripe-style namespace for bulk imports: bring a whole video
// library in with one request. Reach it via client.Imports.
//
// An import is a list of source URLs, each of which becomes a hosted video
// through the same path as [Videos.CreateFromUrl] — the same URL checks, the
// same hosted ladder, the same pricing. The lifecycle:
//
//  1. Create (status draft) with up to 1,000 items, and AddItems for more, up
//     to 10,000 per import. Nothing is fetched or encoded yet; every Create
//     and AddItems returns the import with its quote (Import.GetQuote()).
//  2. Start with a spend cap (MaxSpendEur). Items are dispatched in
//     submission order at a bounded rate that leaves room in your queue.
//  3. If the next item would take the import over its cap, the import pauses
//     with pause reason spend_cap_reached. Raising the cap with Update resumes
//     it.
//  4. When every item has succeeded, failed or been skipped, the import is
//     completed and the import.completed webhook fires once.
//
// Re-running an import is safe: an item whose ExternalId is already held by a
// pending, running or succeeded item of the same app is recorded as skipped
// and creates no video, so submitting the same list again retries exactly the
// items that failed.
type Imports struct {
	client transcodelyv1connect.ImportServiceClient
}

func newImports(c transcodelyv1connect.ImportServiceClient) *Imports {
	return &Imports{client: c}
}

// Create makes an import in draft with its first batch of items (1 to
// 1,000). Nothing is fetched or encoded until [Imports.Start]; the returned
// import carries the quote.
//
// Every item URL is checked up front: one that is not http(s), or that points
// at a private or internal address, fails the whole request with
// invalid_argument, code invalid_input_url, naming the item.
func (i *Imports) Create(ctx context.Context, params *ImportCreateParams) (*Import, error) {
	if params == nil {
		params = &ImportCreateParams{}
	}
	resp, err := i.client.Create(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetImport(), nil
}

// AddItems appends items (1 to 1,000 per call) to a draft import, up to
// 10,000 per import, and returns the import with its recomputed quote.
// Refused with failed_precondition, code import_invalid_state, once the
// import has been started or canceled.
func (i *Imports) AddItems(ctx context.Context, params *ImportAddItemsParams) (*Import, error) {
	if params == nil {
		params = &ImportAddItemsParams{}
	}
	resp, err := i.client.AddItems(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetImport(), nil
}

// Get fetches an import by ID (`imp_*`), with its quote, spend and per-status
// item counts. An unknown ID is a *NotFoundError with code import_not_found.
func (i *Imports) Get(ctx context.Context, id string) (*Import, error) {
	resp, err := i.client.Get(ctx, connect.NewRequest(&v1.GetImportRequest{Id: id}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetImport(), nil
}

// List returns an iterator over imports, newest first. Narrow it with
// ImportListParams.Status.
func (i *Imports) List(ctx context.Context, params *ImportListParams) *Iter[*Import] {
	if params == nil {
		params = &ImportListParams{}
	}
	return newIter(ctx, func(ctx context.Context, cursor string) ([]*Import, string, error) {
		req := proto.Clone(params).(*ImportListParams)
		if req.Pagination == nil {
			req.Pagination = &PaginationRequest{}
		}
		// The first page keeps a caller-supplied starting cursor; every later
		// page carries the server's next_cursor verbatim.
		if cursor != "" {
			req.Pagination.Cursor = cursor
		}
		resp, err := i.client.List(ctx, connect.NewRequest(req))
		if err != nil {
			return nil, "", fromConnectError(err)
		}
		return resp.Msg.GetImports(), resp.Msg.GetPagination().GetNextCursor(), nil
	})
}

// Start starts a draft import. A spend cap is required: set
// ImportStartParams.MaxSpendEur here, or set one at Create or with Update.
// Start enables managed hosting on the app if it is not on yet, exactly as
// [Videos.CreateFromUrl] does. Refused with invalid_argument when the import
// has no pending items.
func (i *Imports) Start(ctx context.Context, params *ImportStartParams) (*Import, error) {
	if params == nil {
		params = &ImportStartParams{}
	}
	resp, err := i.client.Start(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetImport(), nil
}

// Update changes an import's spend cap (MaxSpendEur), while it is draft,
// running or paused. An import paused with pause reason spend_cap_reached
// resumes when the new cap is above SpentEur + ReservedEur; otherwise the cap
// is stored and the import stays paused.
func (i *Imports) Update(ctx context.Context, params *ImportUpdateParams) (*Import, error) {
	if params == nil {
		params = &ImportUpdateParams{}
	}
	resp, err := i.client.Update(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetImport(), nil
}

// Pause pauses a running import (pause reason manual). Items already
// dispatched keep encoding; no new items are dispatched.
func (i *Imports) Pause(ctx context.Context, id string) (*Import, error) {
	resp, err := i.client.Pause(ctx, connect.NewRequest(&v1.PauseImportRequest{Id: id}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetImport(), nil
}

// Resume resumes a paused import, whatever paused it. If the cause is still
// there (the cap is still too low, the app's spend limit is still reached),
// the import pauses again with the same reason on the next dispatch.
func (i *Imports) Resume(ctx context.Context, id string) (*Import, error) {
	resp, err := i.client.Resume(ctx, connect.NewRequest(&v1.ResumeImportRequest{Id: id}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetImport(), nil
}

// Cancel cancels a draft, running or paused import. Items not yet dispatched
// become canceled; videos already encoding finish and their cost still counts
// toward SpentEur. Refused with failed_precondition, code
// import_invalid_state, for a completed or already canceled import.
func (i *Imports) Cancel(ctx context.Context, id string) (*Import, error) {
	resp, err := i.client.Cancel(ctx, connect.NewRequest(&v1.CancelImportRequest{Id: id}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetImport(), nil
}

// ListItems returns an iterator over an import's items (ImportItemListParams.Id)
// in submission order. Set Status to read only, say, the failed ones. Each
// item carries the video it created (VideoId), and a failed item carries the
// standard error code and message (Error).
func (i *Imports) ListItems(ctx context.Context, params *ImportItemListParams) *Iter[*ImportItem] {
	if params == nil {
		params = &ImportItemListParams{}
	}
	return newIter(ctx, func(ctx context.Context, cursor string) ([]*ImportItem, string, error) {
		req := proto.Clone(params).(*ImportItemListParams)
		if req.Pagination == nil {
			req.Pagination = &PaginationRequest{}
		}
		// The first page keeps a caller-supplied starting cursor; every later
		// page carries the server's next_cursor verbatim.
		if cursor != "" {
			req.Pagination.Cursor = cursor
		}
		resp, err := i.client.ListItems(ctx, connect.NewRequest(req))
		if err != nil {
			return nil, "", fromConnectError(err)
		}
		return resp.Msg.GetItems(), resp.Msg.GetPagination().GetNextCursor(), nil
	})
}

// Preview reads a source library (params.Source, e.g. a Vimeo library) and
// says what an import of it would bring in and cost, without creating
// anything: the source account, its folders and videos, which videos can be
// imported and, for the rest, why not (ImportPreviewVideo.Reason), and the
// quote for the importable ones.
//
// Vimeo import is not available yet: until it is, every request with a vimeo
// source is refused with invalid_argument, code parameter_unsupported
// ("Vimeo import is not available yet."), before anything is stored or Vimeo
// is called. Not available for a urls source either. The Vimeo access token
// in params is a secret: never log params.
func (i *Imports) Preview(ctx context.Context, params *ImportPreviewParams) (*ImportPreview, error) {
	if params == nil {
		params = &ImportPreviewParams{}
	}
	resp, err := i.client.Preview(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetPreview(), nil
}

// UpdateSourceCredentials replaces a source-library import's credential
// (params.Vimeo.AccessToken) on a draft, running or paused import. The
// credential is checked against the source first; an import paused with
// ImportPauseReasonSourceCredentialsInvalid or
// ImportPauseReasonSourceCredentialsExpired resumes. The new credential is
// kept for 7 days.
//
// Not available yet, like every Vimeo import request: refused with
// invalid_argument, code parameter_unsupported. The access token is a
// secret: never log params.
func (i *Imports) UpdateSourceCredentials(ctx context.Context, params *ImportUpdateSourceCredentialsParams) (*Import, error) {
	if params == nil {
		params = &ImportUpdateSourceCredentialsParams{}
	}
	resp, err := i.client.UpdateSourceCredentials(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetImport(), nil
}

// ExportMapping downloads the mapping of an import's source videos to the
// videos created from them (params.Id), as CSV (the default) or JSON
// (params.Format): source id and URL, Transcodely video id, player URL and
// embed code, status, which source file was used, and the source's embed
// privacy. Source videos that could not be imported are listed too, with the
// reason. The result carries the file (Content), its ContentType and a
// suggested Filename. It answers for any import; the source columns are
// filled for source-library imports, which are not available yet (see
// [Imports.Preview]).
func (i *Imports) ExportMapping(ctx context.Context, params *ImportExportMappingParams) (*ImportExportMappingResult, error) {
	if params == nil {
		params = &ImportExportMappingParams{}
	}
	resp, err := i.client.ExportMapping(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}
