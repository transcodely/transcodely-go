package transcodely

import (
	"context"
	"io"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// Videos is the Stripe-style namespace for hosted videos and uploads.
// Reach it via client.Videos.
type Videos struct {
	client       transcodelyv1connect.VideoServiceClient
	streamClient transcodelyv1connect.VideoServiceClient
	cfg          *config
}

func newVideos(c, stream transcodelyv1connect.VideoServiceClient, cfg *config) *Videos {
	return &Videos{client: c, streamClient: stream, cfg: cfg}
}

// CreateUpload returns a presigned URL for uploading a single-part file.
// For files >100 MB, prefer CreateMultipartUpload instead.
func (v *Videos) CreateUpload(ctx context.Context, params *UploadCreateParams) (*v1.CreateUploadResponse, error) {
	if params == nil {
		params = &UploadCreateParams{}
	}
	resp, err := v.client.CreateUpload(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// CompleteUpload finalises a single-part upload. The video transitions to
// `processing` and a transcoding job is created automatically.
func (v *Videos) CompleteUpload(ctx context.Context, params *UploadCompleteParams) (*Video, error) {
	if params == nil {
		params = &UploadCompleteParams{}
	}
	resp, err := v.client.CompleteUpload(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetVideo(), nil
}

// CreateFromUrl creates a hosted video from a publicly-reachable http(s) URL
// in a single call, with no presigned-upload round-trip. The video is
// returned in `processing` status; playback/embed URLs populate once it
// reaches `ready` (subscribe to the video.ready webhook event or use Watch).
//
// The call carries an automatic Idempotency-Key, so with an API key the SDK's
// own retry after a lost response returns the first video, or a
// *ConflictError when the API did not keep the response, and never creates a
// second one. Calling CreateFromUrl again is a new request with a new key: if
// a call ended in an *APIConnectionError or a *ConflictError, look for the
// video with [Videos.List] first.
func (v *Videos) CreateFromUrl(ctx context.Context, params *VideoCreateFromUrlParams) (*Video, error) {
	if params == nil {
		params = &VideoCreateFromUrlParams{}
	}
	resp, err := v.client.CreateFromUrl(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetVideo(), nil
}

// CreateMultipartUpload begins a multipart upload session.
func (v *Videos) CreateMultipartUpload(ctx context.Context, params *MultipartCreateParams) (*v1.CreateMultipartUploadResponse, error) {
	if params == nil {
		params = &MultipartCreateParams{}
	}
	resp, err := v.client.CreateMultipartUpload(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// GetUploadPartURLs requests presigned URLs for the given part numbers.
func (v *Videos) GetUploadPartURLs(ctx context.Context, params *MultipartPartURLsParams) (*v1.GetUploadPartUrlsResponse, error) {
	if params == nil {
		params = &MultipartPartURLsParams{}
	}
	resp, err := v.client.GetUploadPartUrls(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// GetMultipartUpload returns an open multipart upload with the parts the
// storage bucket already holds, so a client that lost its state can upload only
// what is missing and then complete. UploadId is optional; the response carries
// it. An upload that is not open (completed, aborted or expired) fails with
// multipart_upload_not_found.
func (v *Videos) GetMultipartUpload(ctx context.Context, params *MultipartGetParams) (*MultipartGetResponse, error) {
	if params == nil {
		params = &MultipartGetParams{}
	}
	resp, err := v.client.GetMultipartUpload(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// CompleteMultipartUpload finalises a multipart upload. Pass the etags
// returned by S3 / GCS for each part.
func (v *Videos) CompleteMultipartUpload(ctx context.Context, params *MultipartCompleteParams) (*Video, error) {
	if params == nil {
		params = &MultipartCompleteParams{}
	}
	resp, err := v.client.CompleteMultipartUpload(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetVideo(), nil
}

// AbortMultipartUpload cancels an in-flight multipart upload and frees
// server-side state.
func (v *Videos) AbortMultipartUpload(ctx context.Context, params *MultipartAbortParams) error {
	if params == nil {
		params = &MultipartAbortParams{}
	}
	_, err := v.client.AbortMultipartUpload(ctx, connect.NewRequest(params))
	if err != nil {
		return fromConnectError(err)
	}
	return nil
}

// Get fetches a video by ID.
func (v *Videos) Get(ctx context.Context, id string) (*Video, error) {
	resp, err := v.client.Get(ctx, connect.NewRequest(&v1.GetVideoRequest{Id: id}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetVideo(), nil
}

// defaultVideoPageSize is the page size Videos.List sends when PageSize is 0.
const defaultVideoPageSize = 20

// List returns an iterator over videos. The Video service uses page-token
// pagination (PageSize / PageToken) rather than the cursor model. PageSize 0
// means 20; set PageToken to resume from a saved next_page_token.
//
// Narrow the listing with Query (a case-insensitive substring of the title,
// description or any tag), Tags (videos carrying every one), and Visibility
// ("public", "unlisted" or "private"); sort it with OrderBy (one of the
// VideoListOrder values, newest first when unset). Every page is requested
// with the same filters and order: a page token is only valid with the ones it
// was issued for, and the server refuses it with *InvalidRequestError
// otherwise. A server older than API 5.54 ignores these fields and returns the
// unfiltered list, newest first.
func (v *Videos) List(ctx context.Context, params *VideoListParams) *Iter[*Video] {
	if params == nil {
		params = &VideoListParams{}
	}
	return newIter(ctx, func(ctx context.Context, cursor string) ([]*Video, string, error) {
		req := proto.Clone(params).(*VideoListParams)
		// Current servers treat 0 as the default (20), but older ones
		// validate page_size 1 to 100 and refuse 0, so send it explicitly.
		if req.PageSize == 0 {
			req.PageSize = defaultVideoPageSize
		}
		if cursor != "" {
			req.PageToken = &cursor
		}
		resp, err := v.client.List(ctx, connect.NewRequest(req))
		if err != nil {
			return nil, "", fromConnectError(err)
		}
		return resp.Msg.GetVideos(), resp.Msg.GetNextPageToken(), nil
	})
}

// Update mutates a video's metadata (title, description, tags, …).
func (v *Videos) Update(ctx context.Context, params *VideoUpdateParams) (*Video, error) {
	if params == nil {
		params = &VideoUpdateParams{}
	}
	resp, err := v.client.Update(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetVideo(), nil
}

// Delete removes a video and its renditions. Storage cleanup is async.
func (v *Videos) Delete(ctx context.Context, id string) error {
	_, err := v.client.Delete(ctx, connect.NewRequest(&v1.DeleteVideoRequest{Id: id}))
	if err != nil {
		return fromConnectError(err)
	}
	return nil
}

// Watch streams video lifecycle events until the video is ready or fails.
func (v *Videos) Watch(ctx context.Context, id string) *Stream[*WatchVideoResponse] {
	return newStream(ctx, v.cfg.maxRetries, nil,
		func(ctx context.Context) (streamConn[*WatchVideoResponse], error) {
			conn, err := v.streamClient.Watch(ctx, connect.NewRequest(&v1.WatchVideoRequest{Id: id}))
			if err != nil {
				return nil, fromConnectError(err)
			}
			return &videoWatchAdapter{stream: conn}, nil
		})
}

// GetUsage returns the usage summary for a billing month.
func (v *Videos) GetUsage(ctx context.Context, billingMonth string) (*UsageSummary, error) {
	req := &v1.GetUsageRequest{}
	if billingMonth != "" {
		req.BillingMonth = &billingMonth
	}
	resp, err := v.client.GetUsage(ctx, connect.NewRequest(req))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetUsage(), nil
}

// GetStats returns playback analytics for a single video: plays, watch time,
// and unique viewers aggregated per UTC day, plus totals across the requested
// date range. The full response is returned unwrapped because it carries both
// the per-day rows and the range totals. Stats come from a best-effort
// playback beacon rolled up hourly, so recent activity may lag by up to an
// hour.
func (v *Videos) GetStats(ctx context.Context, params *VideoGetStatsParams) (*v1.GetStatsResponse, error) {
	if params == nil {
		params = &VideoGetStatsParams{}
	}
	resp, err := v.client.GetStats(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// ListTopVideos returns an app's top videos ranked by plays over a date range.
func (v *Videos) ListTopVideos(ctx context.Context, params *VideoListTopVideosParams) (*v1.ListTopVideosResponse, error) {
	if params == nil {
		params = &VideoListTopVideosParams{}
	}
	resp, err := v.client.ListTopVideos(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// GetPlaybackSeries returns daily playback totals (plays, approximate watch
// time, unique viewers) for an app, or with a dashboard login and no AppId for
// every app of the organization, over a window of at most 90 days. StartDate
// and EndDate are inclusive YYYY-MM-DD UTC days; omitted, the window is the 30
// days ending today. Daily has one row per day, oldest first, including days
// with no playback, so it can be charted as is; StartDate and EndDate on the
// result echo the window actually used. The numbers come from the same hourly
// rollup as [Videos.GetStats] and [Videos.ListTopVideos], so they agree with
// them and lag real time by up to an hour.
func (v *Videos) GetPlaybackSeries(ctx context.Context, params *VideoGetPlaybackSeriesParams) (*VideoGetPlaybackSeriesResult, error) {
	if params == nil {
		params = &VideoGetPlaybackSeriesParams{}
	}
	resp, err := v.client.GetPlaybackSeries(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// GetSourceDownloadUrl returns a short-lived link to a hosted video's
// ORIGINAL source file, exactly as it was uploaded or ingested, while
// Transcodely still stores it: for the app's retention window after the video
// is ready (7 days by default), or for as long as the video is pinned
// (SourcePinned).
//
// When there is no stored source to hand out, the call fails with
// *PreconditionError (failed_precondition): retention already deleted
// it (Video.SourceDeletedAt is set), the video was created by a job that read
// from your own storage, or the upload has not completed. A video of another
// app is a *NotFoundError.
//
// DownloadUrl is a bearer link valid until ExpiresAt (one hour by default):
// anyone holding it can download the file, so do not log or share it. A new
// link is made on every call. A browser following it saves the file, named
// after the video's title (or its id when untitled) with the original's
// extension. The download is not billed.
func (v *Videos) GetSourceDownloadUrl(ctx context.Context, videoID string) (*VideoGetSourceDownloadUrlResult, error) {
	resp, err := v.client.GetSourceDownloadUrl(ctx, connect.NewRequest(&v1.GetSourceDownloadUrlRequest{VideoId: videoID}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// GetSeoMarkup returns ready-to-paste SEO markup for a hosted video, built for
// YOUR watch page (params.WatchUrl, absolute https): a schema.org VideoObject
// JSON-LD block (with chapter Clip key moments when insights are ready), a
// video-sitemap <url> entry, and a server-renderable HTML fragment with the
// summary, key points, chapter links and the full transcript. Every string is
// escaped for its context; paste it as-is.
func (v *Videos) GetSeoMarkup(ctx context.Context, params *VideoGetSeoMarkupParams) (*VideoSeoMarkup, error) {
	if params == nil {
		params = &VideoGetSeoMarkupParams{}
	}
	resp, err := v.client.GetSeoMarkup(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// GenerateInsights generates AI insights (title suggestions, summary, key
// points, chapters, questions, key terms, highlights, topics) from a hosted
// video's existing AI captions, without transcribing again, and returns the
// entry in status pending. It also appears on Video.Insights, and the
// video.insights.ready or video.insights.failed webhook fires when it
// finishes. Billed EUR 0.05 per video plus EUR 0.005 per minute of source at
// list price (a custom rate card may differ; see Apps.GetPricing), charged
// only when the insights become ready.
//
// While an entry for the same video and language is pending, the call returns
// that entry and bills nothing new. Set params.Language when the video has
// several AI caption tracks. A video without AI captions is refused with
// failed_precondition (code captions_required).
func (v *Videos) GenerateInsights(ctx context.Context, params *VideoGenerateInsightsParams) (*TranscriptInsights, error) {
	if params == nil {
		params = &VideoGenerateInsightsParams{}
	}
	resp, err := v.client.GenerateInsights(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetInsights(), nil
}

// GenerateHighlights cuts highlight clips from a hosted video: up to
// Config.MaxCount short MP4s (default 5) around the quotes its ready AI
// insights picked, and returns them in status pending. They also appear on
// Video.Highlights, and the video.highlights.ready (or
// video.highlights.failed, when none could be rendered) webhook fires once
// every one has finished.
//
// Each clip is its own clip job on the video, billed as its rendered
// (clipped) minutes at your effective encoding rate, with no processing fee.
// While any highlight of the video is pending, the call returns the current
// set and bills nothing new; once all are ready or failed, a new call
// replaces them. A video without ready insights is refused with
// failed_precondition (code highlights_require_insights).
func (v *Videos) GenerateHighlights(ctx context.Context, params *VideoGenerateHighlightsParams) ([]*VideoHighlight, error) {
	if params == nil {
		params = &VideoGenerateHighlightsParams{}
	}
	resp, err := v.client.GenerateHighlights(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetHighlights(), nil
}

// TranslateCaptions translates a hosted video's existing AI captions into
// other languages without transcribing again. It creates one captions-only
// job on the video that writes, per target language, a caption track, its
// transcript renditions and (on HLS) a caption rendition in the manifest;
// with IncludeInsights (default true) the ready insights in the source
// language are translated too and appear as one more Video.Insights entry
// per language. The result names the job, the normalized source and target
// languages, the estimated fee, and any target already carried by an
// earlier, still-running job (InFlight; those are not requested again).
//
// Billed as the captions_translation fee: EUR 0.02 per source minute per
// language, at least EUR 0.05 per language, only for languages actually delivered. Set
// params.SourceLanguage when the video has several AI caption tracks. A
// video without AI captions is refused with failed_precondition (code
// captions_required); deployments without the feature refuse it with
// parameter_unsupported.
func (v *Videos) TranslateCaptions(ctx context.Context, params *VideoTranslateCaptionsParams) (*VideoTranslateCaptionsResult, error) {
	if params == nil {
		params = &VideoTranslateCaptionsParams{}
	}
	resp, err := v.client.TranslateCaptions(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// RestyleCaptions re-cuts a hosted video's existing AI captions into cues of
// a new CueStyle without transcribing again: the words and their timings
// come from the track's stored transcript, only their grouping into cues
// changes. It creates a captions-only job on the video (JobId in the
// result). A language keeps one caption track per style
// (VideoTextTrack.StyleVariant): when it has no track in the requested style
// yet the job adds one next to the existing styles (AddsVariant in the
// result), not the default unless params.MakeDefault is set; otherwise that
// style's track is re-cut in place. Insights are kept, and translations keep
// their old cues until translated again.
//
// Free: no captions, translation or processing fee. Set params.Language when
// the video has several AI caption tracks; leave params.CueStyle unset to
// re-cut into the app's current default. Refused with failed_precondition
// (code captions_required, insights_transcript_unavailable or
// captions_job_in_flight) when there is nothing to restyle or a captions job
// of that language is still running.
func (v *Videos) RestyleCaptions(ctx context.Context, params *VideoRestyleCaptionsParams) (*VideoRestyleCaptionsResult, error) {
	if params == nil {
		params = &VideoRestyleCaptionsParams{}
	}
	resp, err := v.client.RestyleCaptions(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// SetDefaultCaptionStyle makes another of a language's caption styles
// (params.StyleVariant: compact, standard or long) its default: the style
// players select for the language and the one labelled with the language
// name alone (VideoTextTrack.IsDefault). The previous default stays
// available under "<language> (<style>)". For a video that streams as HLS
// the master playlist is rewritten and purged from the CDN. Translations of
// the language become stale (VideoTextTrack.Stale) until translated again.
// Free. It returns the video with its text tracks as they are now.
//
// Setting the current default again succeeds and changes nothing. Refused
// with not_found when the video has no AI caption track of that language in
// that style, with failed_precondition (code captions_job_in_flight) while a
// captions job of the language is running, and with unavailable (code
// translation_busy or caption_manifest_busy) when the same request can be
// retried after a few seconds.
func (v *Videos) SetDefaultCaptionStyle(ctx context.Context, params *VideoSetDefaultCaptionStyleParams) (*Video, error) {
	if params == nil {
		params = &VideoSetDefaultCaptionStyleParams{}
	}
	resp, err := v.client.SetDefaultCaptionStyle(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetVideo(), nil
}

// DeleteCaptionStyle removes one style (params.StyleVariant) of a language's
// AI captions: the caption track, its entry in the video's HLS master
// playlist (purged from the CDN) and its files. The language's default style
// cannot be removed, which also keeps a language's only style: make another
// style the default first with SetDefaultCaptionStyle. Free. It returns the
// video with its text tracks as they are now.
//
// Refused with not_found when the video has no AI caption track of that
// language in that style, with invalid_argument (code parameter_invalid)
// when that track is the language's default, and with the same
// captions_job_in_flight, translation_busy and caption_manifest_busy
// refusals as SetDefaultCaptionStyle.
func (v *Videos) DeleteCaptionStyle(ctx context.Context, params *VideoDeleteCaptionStyleParams) (*Video, error) {
	if params == nil {
		params = &VideoDeleteCaptionStyleParams{}
	}
	resp, err := v.client.DeleteCaptionStyle(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetVideo(), nil
}

// GetFreeTrial returns the caller's organization's free captions trial: one
// video with AI captions and AI insights at no charge. FreeTrial.Status is
// "available" when the next upload or URL-ingest with the FreeTrial option
// set will take it, "used" once a video has (FreeTrial.VideoId; a failed
// trial video hands it back), or "unavailable" with
// FreeTrial.UnavailableReason saying why. MaxDurationSeconds and
// MaxUploadBytes give the trial's limits.
func (v *Videos) GetFreeTrial(ctx context.Context, params *VideoGetFreeTrialParams) (*FreeTrial, error) {
	if params == nil {
		params = &VideoGetFreeTrialParams{}
	}
	resp, err := v.client.GetFreeTrial(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetFreeTrial(), nil
}

// CreateTextTrack attaches a caption file you already have (SubRip or WebVTT,
// UTF-8, at most 5 MB) to a hosted video as an uploaded text track. Free. The
// video may be ready or still processing; the app's managed hosting must be
// on.
//
// Set params.Source to one of two shapes:
//
//   - &TextTrackSource{Source: &TextTrackSourceURL{Url: "https://..."}}: the
//     file is downloaded, checked and attached during the call, and the
//     returned TextTrack is "ready".
//   - &TextTrackSource{Source: &TextTrackSourceUpload{Upload:
//     &TextTrackUploadSource{SizeBytes: n}}}: the TextTrack is "processing"
//     and the result carries UploadUrl, signed for exactly n bytes. PUT the
//     file there before UploadUrlExpiresAt, then call
//     [Videos.CompleteTextTrackUpload].
//
// A ready track is listed in Video.TextTracks, shown in the hosted player and,
// when the video streams as HLS, added to its master playlist. It can be the
// source of TranslateCaptions and GenerateInsights.
//
// Refused with invalid_argument and code text_track_invalid when the file is
// not valid (the message says what is wrong and where) or text_track_too_large
// when it is over 5 MB; with already_exists when the video already has an
// uploaded track of that language and kind and Replace is false; and with
// failed_precondition when hosting is off or the video is not ready or
// processing.
func (v *Videos) CreateTextTrack(ctx context.Context, params *VideoCreateTextTrackParams) (*VideoCreateTextTrackResult, error) {
	if params == nil {
		params = &VideoCreateTextTrackParams{}
	}
	resp, err := v.client.CreateTextTrack(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// CompleteTextTrackUpload finishes a track created with an upload source once
// its file has been PUT to the upload URL: the file is read, checked and
// attached as a URL source is, and the track is returned "ready".
//
// A refused file marks the track "failed" (VideoTextTrack.FailureMessage says
// why) and returns the same text_track_invalid or text_track_too_large error.
// A file that was never uploaded is refused with failed_precondition and code
// text_track_upload_missing, and the track stays "processing" so the upload
// can be retried. Calling it again on a ready track returns the track
// unchanged.
func (v *Videos) CompleteTextTrackUpload(ctx context.Context, params *VideoCompleteTextTrackUploadParams) (*VideoTextTrack, error) {
	if params == nil {
		params = &VideoCompleteTextTrackUploadParams{}
	}
	resp, err := v.client.CompleteTextTrackUpload(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetTextTrack(), nil
}

// DeleteTextTrack removes a track attached with [Videos.CreateTextTrack]: its
// entry in the video's HLS master playlist, the track and its files. Free. It
// returns the video with its text tracks as they are now. Only uploaded tracks
// can be removed here (AI caption styles go through DeleteCaptionStyle); any
// other track ID is a *NotFoundError with code text_track_not_found.
func (v *Videos) DeleteTextTrack(ctx context.Context, params *VideoDeleteTextTrackParams) (*Video, error) {
	if params == nil {
		params = &VideoDeleteTextTrackParams{}
	}
	resp, err := v.client.DeleteTextTrack(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetVideo(), nil
}

// CreatePlaybackToken mints a playback token that lets one viewer watch one
// video (params.VideoId, any visibility) in the hosted player, including a
// private video. Call it from your server, never from a browser. The result
// carries the token ("ptk_…"), its expiry and PlayerUrl, the hosted player
// page with the token, ready to use as an iframe src. The token is a
// credential: never log it or the PlayerUrl.
//
// Optional: ViewerId (your own opaque id for the viewer, 1 to 128
// characters, no control characters; it enables viewer progress, see
// [Videos.GetViewerProgress]), ExpiresIn (seconds, 60 to 86400, default
// 14400), OverlayText (1 to 80 characters drawn over the video), MaxResolution
// ("480p", "720p", "1080p", "1440p" or "2160p") and CompleteAt (the share of
// the video the viewer must play before their record is completed, 0.1 to
// 1.0, default 0.9).
//
// The token is signed with the app's newest active playback signing key; an
// app without one gets a key created first (its secret is never shown; rotate
// it to get one). Tokens are not stored and cannot be revoked one by one:
// rotate the signing key with ExpirePreviousIn 0 to revoke every token it
// signed. To sign a token with no network call, use [SignPlaybackToken].
func (v *Videos) CreatePlaybackToken(ctx context.Context, params *VideoCreatePlaybackTokenParams) (*VideoCreatePlaybackTokenResult, error) {
	if params == nil {
		params = &VideoCreatePlaybackTokenParams{}
	}
	resp, err := v.client.CreatePlaybackToken(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// GetViewerProgress returns one viewer's progress through one video in the
// hosted player (params.VideoId, params.ViewerId): resume position, seconds
// actually played (PlayedSeconds), share played (PercentPlayed) and
// completion. Progress is recorded only for player pages opened with a
// playback token that carries a viewer id. When nothing has been recorded yet
// it is a *NotFoundError with code viewer_progress_not_found; treat that as
// "not started".
func (v *Videos) GetViewerProgress(ctx context.Context, params *VideoGetViewerProgressParams) (*ViewerProgress, error) {
	if params == nil {
		params = &VideoGetViewerProgressParams{}
	}
	resp, err := v.client.GetViewerProgress(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetProgress(), nil
}

// ListViewerProgress returns an iterator over progress records in the app,
// most recently updated first: one viewer's (params.ViewerId), every viewer's
// of one video (params.VideoId), or every viewer's of the videos carrying a
// tag (params.Tag). Exactly one of the three is required; Completed and
// UpdatedAfter narrow the list, PageSize (1 to 100, default 20) sets the page
// size. A record that is still being played can move between pages during a
// walk.
func (v *Videos) ListViewerProgress(ctx context.Context, params *VideoListViewerProgressParams) *Iter[*ViewerProgress] {
	if params == nil {
		params = &VideoListViewerProgressParams{}
	}
	return newIter(ctx, func(ctx context.Context, cursor string) ([]*ViewerProgress, string, error) {
		req := proto.Clone(params).(*VideoListViewerProgressParams)
		if cursor != "" {
			req.PageToken = &cursor
		}
		resp, err := v.client.ListViewerProgress(ctx, connect.NewRequest(req))
		if err != nil {
			return nil, "", fromConnectError(err)
		}
		return resp.Msg.GetProgress(), resp.Msg.GetNextPageToken(), nil
	})
}

// DeleteViewerData deletes every progress record of one viewer
// (params.ViewerId) in the app, for an erasure request, and returns how many
// were deleted (DeletedCount; 0 is not an error). It works for a suspended
// app too. It also withdraws every ready progress export of the app that
// covers one of the viewer's videos or a deleted video, and exports still
// being built are built again without the viewer. A player page still open
// with a valid playback token can record the viewer again until that token
// expires.
//
// A retry after a lost response deletes nothing more and reports
// DeletedCount 0: the count is that of the attempt that answered.
func (v *Videos) DeleteViewerData(ctx context.Context, params *VideoDeleteViewerDataParams) (*VideoDeleteViewerDataResult, error) {
	if params == nil {
		params = &VideoDeleteViewerDataParams{}
	}
	resp, err := v.client.DeleteViewerData(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// SummarizeViewerProgress returns a progress roll-up across the videos
// carrying a tag (params.Tag, for a course) or an explicit list of up to 200
// videos (params.VideoIds): viewers and completions per video, the mean share
// played, and how many viewers completed every video. Progress counts what
// was played; it does not measure attention.
func (v *Videos) SummarizeViewerProgress(ctx context.Context, params *VideoSummarizeViewerProgressParams) (*ViewerProgressSummary, error) {
	if params == nil {
		params = &VideoSummarizeViewerProgressParams{}
	}
	resp, err := v.client.SummarizeViewerProgress(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetSummary(), nil
}

// CreateProgressExport starts a CSV export of the progress records of one
// video (params.VideoId) or of the videos carrying a tag (params.Tag),
// optionally only records updated after params.UpdatedAfter. The file is
// built in the background: poll [Videos.GetProgressExport] until the status
// is ProgressExportStatusReady, then download it from DownloadUrl.
//
// At most 5 exports per app per hour; a sixth is a *RateLimitError with code
// progress_export_rate_limited. The client retries it a few times like every
// rate limit, which does not help within the hour: wait, or download a ready
// export again with GetProgressExport.
//
// No automatic Idempotency-Key is sent: there is no way to look an export up
// except by the id this call returns, so a retry after a lost response
// starts a second export (counted against the 5) rather than answering a
// conflict that would hide both ids.
func (v *Videos) CreateProgressExport(ctx context.Context, params *VideoCreateProgressExportParams) (*ProgressExport, error) {
	if params == nil {
		params = &VideoCreateProgressExportParams{}
	}
	resp, err := v.client.CreateProgressExport(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetExport(), nil
}

// GetProgressExport fetches a progress export by ID (`pex_*`). While it is
// ready, DownloadUrl is a fresh link valid for one hour, made on every call.
// Treat the link like a password: anyone holding it can download the file
// until it expires. An unknown ID is a *NotFoundError with code
// progress_export_not_found.
func (v *Videos) GetProgressExport(ctx context.Context, id string) (*ProgressExport, error) {
	resp, err := v.client.GetProgressExport(ctx, connect.NewRequest(&v1.GetProgressExportRequest{Id: id}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetExport(), nil
}

type videoWatchAdapter struct {
	stream *connect.ServerStreamForClient[v1.WatchVideoResponse]
}

func (a *videoWatchAdapter) Recv() (*WatchVideoResponse, error) {
	if !a.stream.Receive() {
		if err := a.stream.Err(); err != nil {
			return nil, fromConnectError(err)
		}
		return nil, io.EOF
	}
	return a.stream.Msg(), nil
}

func (a *videoWatchAdapter) Close() error {
	if a.stream == nil {
		return nil
	}
	return a.stream.Close()
}
