package transcodely

import v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"

// Re-exports of every public proto message and enum so callers never need to
// import the internal gen path. The underlying types are protobuf messages —
// every field is accessed through generated getters (e.g. job.GetId()) which
// are nil-safe.

// ---------- Core entities ----------

type (
	Job                 = v1.Job
	JobOutput           = v1.JobOutput
	OutputVariantResult = v1.OutputVariantResult
	OutputSpec          = v1.OutputSpec
	VideoVariant        = v1.VideoVariant
	AudioTrackConfig    = v1.AudioTrackConfig
	HLSConfig           = v1.HLSConfig
	DASHConfig          = v1.DASHConfig
	SegmentConfig       = v1.SegmentConfig
	ExecutionTiming     = v1.ExecutionTiming

	// InputTransfer is how much of a job's source has been fetched so far.
	// Reach it through Job.GetInputTransfer(), which is nil except while the
	// source is being fetched; nil does not mean that a job is stuck.
	// TotalBytes is nil when the size of the source is not known, so check it
	// before computing a percentage.
	InputTransfer = v1.InputTransfer

	// OutputReport is what a produced file turned out to be — container, video
	// and audio properties, and duration, measured from the encoded file rather
	// than copied from the request — together with the verdict of comparing
	// those measurements against what the output asked for. Reach it through
	// JobOutput.GetReport(), which is nil until the output has been measured;
	// absence means "not measured", never "nothing wrong".
	//
	// For a multi-rendition output (an ABR ladder, HLS, DASH, adaptive) the
	// facts describe the highest-resolution rendition, which is also the one
	// the verdict judges.
	OutputReport = v1.OutputReport
	// OutputReportVideo holds the measured properties of a produced video
	// stream: codec, profile, level, pixel format, dimensions, frame rate,
	// bitrate, color signaling and HDR format.
	OutputReportVideo = v1.OutputReportVideo
	// OutputReportColor holds the color signaling read from a produced video
	// stream: primaries, transfer, matrix and range.
	OutputReportColor = v1.OutputReportColor
	// OutputReportAudio holds the measured properties of one produced audio
	// stream: codec, channels, sample rate, bitrate and language tag.
	OutputReportAudio = v1.OutputReportAudio
	// OutputReportVerdict answers whether the produced file matches what was
	// requested, and lists every property that does not. Properties the request
	// left open are not checked and cannot make GetMatchesRequest() false.
	OutputReportVerdict = v1.OutputReportVerdict
	// OutputReportMismatch names one property that differs, from a fixed
	// vocabulary ("video.codec", "video.resolution", "duration_seconds", ...),
	// with the requested and produced values beside it. Branch on GetField(),
	// not on the values.
	OutputReportMismatch = v1.OutputReportMismatch
	// OutputReportContentAware is what the content-aware analysis decided for
	// one output: the VMAF target the search aimed at, the score it reached on
	// its samples, and the CRF it settled on. Reach it through
	// OutputReport.GetContentAware(), which is nil on every ordinary output and
	// also on a content-aware output whose analysis never reported — that
	// encode fell back to the quality tier's own CRF.
	//
	// These describe the SEARCH, not the finished file. The search runs on
	// short samples taken before the real encode starts, so GetVmafAchieved()
	// scores those samples and never the delivered output, which is not scored
	// at all. The facts about the delivered file are the other OutputReport
	// fields.
	//
	// GetSeedCrf() is the CRF the rung would have used without the search, so
	// comparing it with GetCrfChosen() shows what per-title changed.
	// GetMetTarget() reports whether the search actually reached the target: a
	// false means GetCrfChosen() is the best of a set that all fell short.
	// GetProbes() is every point it measured, empty on analyses that predate
	// probe reporting.
	OutputReportContentAware = v1.OutputReportContentAware
	// OutputReportContentAwareProbe is one measured point on the search's
	// VMAF/CRF curve: a short cut of the source encoded at GetCrf() and scored
	// at GetVmaf(). GetBitrateKbps() is that sample's VIDEO-ONLY rate — the
	// search's cuts carry no audio, subtitles or data — so it compares with
	// another probe but never with a delivered file's muxed bitrate.
	OutputReportContentAwareProbe = v1.OutputReportContentAwareProbe

	PricingSnapshot        = v1.PricingSnapshot
	VariantPricingSnapshot = v1.VariantPricingSnapshot
	JobFee                 = v1.JobFee

	// JobCostBreakdown itemizes a job's totals — one line per output, one per
	// fee, the minimum-charge top-up when the per-job floor raised a total, and
	// a signed adjustment carrying anything the itemized lines don't account
	// for. The lines always sum to total_estimated_cost / total_actual_cost, so
	// render a cost from these rather than from the per-output cost fields,
	// which do not add up to the bill whenever the minimum charge binds.
	JobCostBreakdown = v1.JobCostBreakdown
	JobCostLine      = v1.JobCostLine

	Video          = v1.Video
	VideoRendition = v1.VideoRendition
	// VideoCostLine is one line of Video.CostBreakdown: how much of
	// Video.TotalCost one kind of charge ("encoding", "processing",
	// "captions", ...) accounts for. The lines add up to TotalCost; show an
	// unrecognized kind as a generic line rather than dropping it.
	VideoCostLine  = v1.VideoCostLine
	VideoTextTrack = v1.VideoTextTrack

	// TextTrackSource says where a caption file attached with
	// [Videos.CreateTextTrack] comes from: exactly one of a URL
	// (TextTrackSourceURL) or a direct upload of SizeBytes bytes
	// (TextTrackSourceUpload wrapping a TextTrackUploadSource). Set it as
	// &TextTrackSource{Source: &TextTrackSourceURL{Url: "https://..."}}.
	TextTrackSource       = v1.TextTrackSource
	TextTrackSourceURL    = v1.TextTrackSource_Url
	TextTrackSourceUpload = v1.TextTrackSource_Upload
	TextTrackUploadSource = v1.TextTrackUploadSource

	// FreeTrial is an organization's free captions trial (see Videos.GetFreeTrial);
	// FreeTrialOptions rides on the upload / URL-ingest params (FreeTrial field)
	// and VideoFreeTrial reports on a Video how it used the trial.
	FreeTrial        = v1.FreeTrial
	FreeTrialOptions = v1.FreeTrialOptions
	VideoFreeTrial   = v1.VideoFreeTrial
	UploadPart       = v1.UploadPart
	CompletedPart    = v1.CompletedPart
	// UploadedPart is a part of an open multipart upload the storage bucket
	// already holds (see Videos.GetMultipartUpload).
	UploadedPart = v1.UploadedPart
	UsageSummary = v1.UsageSummary
	DailyUsage   = v1.DailyUsage

	// RegionEgressUsage is one delivery region's share of a UsageSummary's
	// egress; RegionEgressBytes is the same per day on a DailyUsage.
	RegionEgressUsage = v1.RegionEgressUsage
	RegionEgressBytes = v1.RegionEgressBytes

	Preset        = v1.Preset
	PresetVariant = v1.PresetVariant
	VideoSettings = v1.VideoSettings
	AudioSettings = v1.AudioSettings

	Origin           = v1.Origin
	OriginRef        = v1.OriginRef
	GcsCredentials   = v1.GcsCredentials
	S3Credentials    = v1.S3Credentials
	HttpCredentials  = v1.HttpCredentials
	GcsOriginConfig  = v1.GcsOriginConfig
	S3OriginConfig   = v1.S3OriginConfig
	HttpOriginConfig = v1.HttpOriginConfig
	R2OriginConfig   = v1.R2OriginConfig
	ValidationResult = v1.ValidationResult

	// IngestRule is a standing instruction on one storage origin: when an
	// object matching Filters appears, create the job in Action. Its
	// EndpointUrl is where the storage provider posts; SecretPrefix and
	// SecretHint are all that remains of the inbound secret after creation.
	// StorageEvent is one delivery and what came of it — read them with
	// [IngestRules.ListEvents].
	IngestRule        = v1.IngestRule
	IngestRuleFilters = v1.IngestRuleFilters
	IngestRuleAction  = v1.IngestRuleAction
	StorageEvent      = v1.StorageEvent

	// Import is one bulk import: its status (and PauseReason while paused),
	// spend cap, spend so far, quote and per-status item counts. ImportItem
	// is one of its sources and what became of it — the video it created,
	// or why it failed (ImportItemError) or was skipped. ImportItemInput is a
	// source as you submit it; ImportDefaults applies to every item that
	// does not override it. See [Imports].
	Import               = v1.Import
	ImportSource         = v1.ImportSource
	ImportDefaults       = v1.ImportDefaults
	ImportTextTrackInput = v1.ImportTextTrackInput
	ImportItemInput      = v1.ImportItemInput
	ImportQuote          = v1.ImportQuote
	ImportCounts         = v1.ImportCounts
	ImportItem           = v1.ImportItem
	ImportItemError      = v1.ImportItemError
	ImportItemWarning    = v1.ImportItemWarning

	App                 = v1.App
	HostingConfig       = v1.HostingConfig
	AutoProfileDefaults = v1.AutoProfileDefaults
	AppSpend            = v1.GetSpendResponse

	// AppPricing is the price list an app pays (client.Apps.GetPricing): every
	// chargeable item with its effective rate, whether the account has a custom
	// rate for it, and the public list price. PricingEntry is one item.
	AppPricing   = v1.GetPricingResponse
	PricingEntry = v1.PricingEntry

	// PlayerConfig configures the hosted player and embeds for every video in
	// an app; CaptionStyle is its caption-rendering half (background color and
	// opacity, text color, text-size multiplier). Update via
	// client.Apps.UpdatePlayerConfig — merge semantics: unset fields keep
	// their stored value, an empty color string clears back to the player
	// default.
	PlayerConfig = v1.PlayerConfig
	CaptionStyle = v1.CaptionStyle

	APIKey = v1.APIKey

	// Invoice is one billing period's statement; InvoiceLineItem is one line of
	// its breakdown. Read them through client.Billing — see [Billing] for why
	// an API key cannot.
	Invoice         = v1.Invoice
	InvoiceLineItem = v1.InvoiceLineItem

	// BillingProfile is the organization's payment standing: whether the
	// provider holds a chargeable payment method, and the methods it will
	// describe for display. BillingPortalSession is a short-lived link into the
	// provider's hosted portal, which is the only place a card is added or
	// replaced — card details never reach this SDK.
	//
	// A BillingPaymentMethod frequently arrives with no Brand or Last4 even
	// when the card works; render it as "Card on file" rather than treating the
	// absent digits as an error.
	BillingProfile       = v1.BillingProfile
	BillingPaymentMethod = v1.BillingPaymentMethod
	BillingPortalSession = v1.BillingPortalSession

	// Budget is the organization's monthly budget together with the spend it is
	// measured against. It is telemetry, not a control: crossing 100% sends an
	// email and nothing else. The hard cap is App.MonthlySpendLimitEur, set via
	// [Apps.SetSpendLimit].
	Budget = v1.Budget

	// OutstandingBalance is usage accrued but not yet billed, plus the
	// threshold it is measured against. Reminders start at 80% and restrict
	// nothing; only at HardStopCents — twice the threshold — are new jobs
	// refused, with error code "outstanding_balance_exceeded". Work already
	// queued keeps running and playback keeps serving.
	OutstandingBalance = v1.OutstandingBalance

	// Settlement is the statement produced by paying an outstanding balance
	// mid-cycle. Its InvoiceId names an ordinary invoice, readable through
	// [Billing.GetInvoice].
	Settlement = v1.Settlement

	Organization          = v1.Organization
	Membership            = v1.Membership
	MembershipWithUser    = v1.MembershipWithUser
	User                  = v1.User
	UserWithOrganizations = v1.UserWithOrganizations
	UserOrganization      = v1.UserOrganization

	HealthCheckResponse = v1.HealthCheckResponse
	ComponentHealth     = v1.ComponentHealth

	WebhookEndpoint       = v1.WebhookEndpoint
	WebhookDelivery       = v1.WebhookDelivery
	EndpointHealth        = v1.GetEndpointHealthResponse
	EndpointHealthSummary = v1.EndpointHealthSummary
	HealthBucket          = v1.HealthBucket

	ErrorDetails        = v1.ErrorDetails
	ProtoFieldViolation = v1.FieldViolation
)

// ---------- Feature configs ----------
// Output-level toggles that ride inside an OutputSpec or PresetVariant.

type (
	DRMConfig       = v1.DRMConfig
	BYOKConfig      = v1.BYOKConfig
	KeyServerConfig = v1.KeyServerConfig

	HDRConfig = v1.HDRConfig

	// ContentAwareConfig tunes one output's encode to its content, billed at 1.5x
	// when the analysis shapes the encode. Both modes are accepted at create.
	//
	// ContentAwareModePerTitle: the worker finds the CRF this source needs to reach the VMAF
	// target and encodes the declared ladder at it. The ladder is unchanged, so the
	// price quoted at create still holds. It needs at least one video rendition that
	// is not pinned to an explicit bitrate ("parameter_incompatible" at create) and
	// a source of at least 120 seconds ("per_title_source_too_short", at probe).
	//
	// ContentAwareModeAutoABR (hls, dash or adaptive outputs only): declare one seed video
	// rendition with no resolution, width, height or bitrate, plus optional bounds in
	// AutoABRConfig. The API expands the seed into a ceiling of standard rungs
	// (480p up to 1080p by default, never above the source), the worker drops the
	// rungs the content does not need, and you are billed for the rungs rendered,
	// never above the estimate. On a source too short to analyse, the whole ceiling
	// renders at the quality tier's static settings and is billed at 1.0x.
	//
	// Either mode is refused with "parameter_forbidden" on an output that has an
	// HDRModeTonemap variant, and an auto_abr block sent with per_title is
	// refused the same way. What the analysis decided comes back on
	// OutputReport.GetContentAware().
	ContentAwareConfig = v1.ContentAwareConfig
	AutoABRConfig      = v1.AutoABRConfig
	ContentAnalysis    = v1.ContentAnalysis

	SubtitleTrack  = v1.SubtitleTrack
	SubtitleResult = v1.SubtitleResult
	BurnInStyle    = v1.BurnInStyle

	// CueStyle sets how AI captions are cut into cues: a CueStylePreset to
	// start from and/or explicit limits (characters per line, lines, seconds
	// on screen). Set it on a generate SubtitleTrack, on the inline-captions
	// upload/from-URL params, as an app default (App.CueStyle), or re-cut
	// existing captions with Videos.RestyleCaptions. Responses carry it
	// resolved (VideoTextTrack.CueStyle).
	CueStyle = v1.CueStyle

	// ChapterPoint and ChapterResult carry the opt-in auto-chapters pass over
	// generated captions (SubtitleTrack.generate_chapters). Not yet populated:
	// auto-chapters is rolling out together with the `generate` subtitle
	// operation. Exported ahead of the rollout so consumers can code against
	// the shape now.
	ChapterPoint  = v1.ChapterPoint
	ChapterResult = v1.ChapterResult

	// TranscriptOptions and InsightsOptions ride on a `generate` SubtitleTrack
	// (Transcript / Insights fields). Every generate track writes three
	// transcript renditions (json, txt, md) next to the caption file, reported
	// as TranscriptRendition entries on SubtitleResult.TranscriptRenditions and
	// VideoTextTrack.TranscriptRenditions. Insights are an opt-in pass over the
	// transcript, reported as TranscriptInsights on Job.Insights and
	// Video.Insights (status pending -> ready | failed). Videos.GenerateInsights
	// runs the same pass over a hosted video's existing captions (source video).
	TranscriptOptions   = v1.TranscriptOptions
	InsightsOptions     = v1.InsightsOptions
	TranscriptRendition = v1.TranscriptRendition
	TranscriptInsights  = v1.TranscriptInsights
	InsightsQuestion    = v1.InsightsQuestion
	InsightsTerm        = v1.InsightsTerm
	InsightsHighlight   = v1.InsightsHighlight

	// HighlightsConfig chooses highlight clips from a hosted video's ready
	// insights (on the create requests' Highlights field, or the Config of
	// Videos.GenerateHighlights). VideoHighlight is one rendered clip, listed
	// on Video.Highlights (status pending -> ready | failed).
	HighlightsConfig = v1.HighlightsConfig
	VideoHighlight   = v1.VideoHighlight

	// TranslationInFlight is one target language a TranslateCaptions call did
	// not request again because an earlier, still-running job already carries
	// it (Videos.TranslateCaptions result, InFlight).
	TranslationInFlight = v1.TranslationInFlight

	WatermarkConfig         = v1.WatermarkConfig
	WatermarkPixelPlacement = v1.WatermarkPixelPlacement

	ThumbnailSpec   = v1.ThumbnailSpec
	ThumbnailResult = v1.ThumbnailResult

	StreamingConfig = v1.StreamingConfig

	// ClipConfig trims the input to a sub-range before encoding. It rides on a
	// JobCreateParams (Clip field) and applies job-wide: every output is
	// encoded from the clipped range, and thumbnails/sprites are computed
	// within it. Cuts are frame-accurate (outputs are always re-encoded), and
	// billing keys off the produced output duration, so clipping reduces cost.
	ClipConfig = v1.ClipConfig

	H264Options = v1.H264Options
	H265Options = v1.H265Options
	VP9Options  = v1.VP9Options
	AV1Options  = v1.AV1Options

	InputMetadata      = v1.InputMetadata
	VideoStreamInfo    = v1.VideoStreamInfo
	AudioStreamInfo    = v1.AudioStreamInfo
	SubtitleStreamInfo = v1.SubtitleStreamInfo
)

// ---------- Watch events ----------

type (
	WatchJobResponse   = v1.WatchJobResponse
	WatchVideoResponse = v1.WatchVideoResponse
)

// ---------- Param types — re-exported request messages ----------

type (
	JobCreateParams                   = v1.CreateJobRequest
	JobListParams                     = v1.ListJobsRequest
	VideoListParams                   = v1.ListVideosRequest
	VideoUpdateParams                 = v1.UpdateVideoRequest
	VideoGetStatsParams               = v1.GetStatsRequest
	VideoListTopVideosParams          = v1.ListTopVideosRequest
	VideoGetSeoMarkupParams           = v1.GetSeoMarkupRequest
	VideoSeoMarkup                    = v1.GetSeoMarkupResponse
	VideoGenerateInsightsParams       = v1.GenerateInsightsRequest
	VideoGenerateInsightsResult       = v1.GenerateInsightsResponse
	VideoGenerateHighlightsParams     = v1.GenerateHighlightsRequest
	VideoGenerateHighlightsResult     = v1.GenerateHighlightsResponse
	VideoTranslateCaptionsParams      = v1.TranslateCaptionsRequest
	VideoTranslateCaptionsResult      = v1.TranslateCaptionsResponse
	VideoRestyleCaptionsParams        = v1.RestyleCaptionsRequest
	VideoRestyleCaptionsResult        = v1.RestyleCaptionsResponse
	VideoSetDefaultCaptionStyleParams = v1.SetDefaultCaptionStyleRequest
	VideoSetDefaultCaptionStyleResult = v1.SetDefaultCaptionStyleResponse
	VideoDeleteCaptionStyleParams     = v1.DeleteCaptionStyleRequest
	VideoDeleteCaptionStyleResult     = v1.DeleteCaptionStyleResponse
	VideoGetFreeTrialParams           = v1.GetFreeTrialRequest
	VideoGetFreeTrialResult           = v1.GetFreeTrialResponse

	// VideoCreateTextTrackResult carries the new TextTrack and, for an upload
	// source, the UploadUrl to PUT the file to and when it expires.
	VideoCreateTextTrackParams         = v1.CreateTextTrackRequest
	VideoCreateTextTrackResult         = v1.CreateTextTrackResponse
	VideoCompleteTextTrackUploadParams = v1.CompleteTextTrackUploadRequest
	VideoCompleteTextTrackUploadResult = v1.CompleteTextTrackUploadResponse
	VideoDeleteTextTrackParams         = v1.DeleteTextTrackRequest
	VideoDeleteTextTrackResult         = v1.DeleteTextTrackResponse
	PresetCreateParams                 = v1.CreatePresetRequest
	PresetUpdateParams                 = v1.UpdatePresetRequest
	PresetListParams                   = v1.ListPresetsRequest
	OriginCreateParams                 = v1.CreateOriginRequest
	OriginUpdateParams                 = v1.UpdateOriginRequest
	OriginListParams                   = v1.ListOriginsRequest
	AppCreateParams                    = v1.CreateAppRequest
	AppUpdateParams                    = v1.UpdateAppRequest
	AppListParams                      = v1.ListAppsRequest
	AppUpdateHostingConfigParams       = v1.UpdateHostingConfigRequest
	AppUpdatePlayerConfigParams        = v1.UpdatePlayerConfigRequest
	AppUpdateSpendLimitParams          = v1.UpdateSpendLimitRequest
	AppUpdateSpendLimitResponse        = v1.UpdateSpendLimitResponse
	AppGetSpendParams                  = v1.GetSpendRequest
	AppGetPricingParams                = v1.GetPricingRequest
	APIKeyCreateParams                 = v1.CreateAPIKeyRequest
	APIKeyListParams                   = v1.ListAPIKeysRequest
	OrgCreateParams                    = v1.CreateOrganizationRequest
	OrgUpdateParams                    = v1.UpdateOrganizationRequest
	OrgListParams                      = v1.ListOrganizationsRequest
	MembershipListParams               = v1.ListMembershipsRequest
	UserUpdateMeParams                 = v1.UpdateMeRequest
	UserListParams                     = v1.ListUsersRequest
	UploadCreateParams                 = v1.CreateUploadRequest
	UploadCompleteParams               = v1.CompleteUploadRequest
	VideoCreateFromUrlParams           = v1.CreateFromUrlRequest
	MultipartCreateParams              = v1.CreateMultipartUploadRequest
	MultipartPartURLsParams            = v1.GetUploadPartUrlsRequest
	MultipartGetParams                 = v1.GetMultipartUploadRequest
	MultipartGetResponse               = v1.GetMultipartUploadResponse
	MultipartCompleteParams            = v1.CompleteMultipartUploadRequest
	MultipartAbortParams               = v1.AbortMultipartUploadRequest

	IngestRuleCreateParams = v1.CreateIngestRuleRequest
	IngestRuleUpdateParams = v1.UpdateIngestRuleRequest
	IngestRuleListParams   = v1.ListIngestRulesRequest
	IngestEventListParams  = v1.ListIngestEventsRequest
	IngestRuleTestParams   = v1.TestIngestRuleRequest

	// IngestRuleTestResult is a dry run's answer: whether the object would
	// produce a job, why not when it would not, and — when it would — the
	// exact CreateJobRequest the rule would submit.
	IngestRuleTestResult = v1.TestIngestRuleResponse

	// Bulk import requests and responses. The [Imports] methods return the
	// Import (or an iterator) unwrapped; the Result aliases are the full
	// response messages.
	ImportCreateParams   = v1.CreateImportRequest
	ImportCreateResult   = v1.CreateImportResponse
	ImportAddItemsParams = v1.AddImportItemsRequest
	ImportAddItemsResult = v1.AddImportItemsResponse
	ImportGetParams      = v1.GetImportRequest
	ImportGetResult      = v1.GetImportResponse
	ImportListParams     = v1.ListImportsRequest
	ImportListResult     = v1.ListImportsResponse
	ImportStartParams    = v1.StartImportRequest
	ImportStartResult    = v1.StartImportResponse
	ImportUpdateParams   = v1.UpdateImportRequest
	ImportUpdateResult   = v1.UpdateImportResponse
	ImportPauseParams    = v1.PauseImportRequest
	ImportPauseResult    = v1.PauseImportResponse
	ImportResumeParams   = v1.ResumeImportRequest
	ImportResumeResult   = v1.ResumeImportResponse
	ImportCancelParams   = v1.CancelImportRequest
	ImportCancelResult   = v1.CancelImportResponse
	ImportItemListParams = v1.ListImportItemsRequest
	ImportItemListResult = v1.ListImportItemsResponse

	InvoiceListParams = v1.ListInvoicesRequest

	// BudgetUpdateParams sets or clears the monthly budget. Omitting AmountEur
	// clears it — see [Billing.ClearBudget].
	BudgetUpdateParams = v1.UpdateBudgetRequest

	// SettlementResult carries both halves of a mid-cycle settlement: the
	// statement that was produced, and the balance as it now stands (zero, with
	// any admission block lifted).
	SettlementResult = v1.SettleOutstandingBalanceResponse

	WebhookEndpointCreateParams = v1.CreateWebhookEndpointRequest
	WebhookEndpointUpdateParams = v1.UpdateWebhookEndpointRequest
	WebhookEndpointListParams   = v1.ListWebhookEndpointsRequest
	WebhookDeliveryListParams   = v1.ListWebhookDeliveriesRequest
	EventListParams             = v1.ListEventsRequest
)

// ---------- Pagination wire types ----------

type (
	PaginationRequest  = v1.PaginationRequest
	PaginationResponse = v1.PaginationResponse
)

// ---------- Enums ----------
// Use the typed aliases below instead of the verbose generated constants.

type (
	JobStatus       = v1.JobStatus
	JobPriority     = v1.JobPriority
	JobCostLineType = v1.JobCostLineType
	OutputStatus    = v1.OutputStatus
	OutputFormat    = v1.OutputFormat
	WatchEventType  = v1.WatchEventType

	VideoCodec     = v1.VideoCodec
	AudioCodec     = v1.AudioCodec
	Container      = v1.Container
	Resolution     = v1.Resolution
	QualityTier    = v1.QualityTier
	ContentType    = v1.ContentType
	DeliveryFormat = v1.DeliveryFormat
	BitrateMode    = v1.BitrateMode

	DRMSystem        = v1.DRMSystem
	EncryptionScheme = v1.EncryptionScheme

	HDRFormat   = v1.HDRFormat
	HDRMode     = v1.HDRMode
	ToneMapping = v1.ToneMapping

	ContentAwareMode = v1.ContentAwareMode

	SubtitleOperation = v1.SubtitleOperation
	SubtitleFormat    = v1.SubtitleFormat

	TranscriptStyle  = v1.TranscriptStyle
	TranscriptFormat = v1.TranscriptFormat
	InsightsStatus   = v1.InsightsStatus
	InsightsSource   = v1.InsightsSource
	CueStylePreset   = v1.CueStylePreset

	VideoHighlightStatus = v1.VideoHighlightStatus

	WatermarkAnchor = v1.WatermarkAnchor

	ThumbnailMode   = v1.ThumbnailMode
	ThumbnailFormat = v1.ThumbnailFormat

	HLSSegmentFormat = v1.HLSSegmentFormat
	HLSPlaylistType  = v1.HLSPlaylistType
	GOPAlignmentMode = v1.GOPAlignmentMode

	OriginProvider   = v1.OriginProvider
	OriginPermission = v1.OriginPermission
	OriginStatus     = v1.OriginStatus
	R2Jurisdiction   = v1.R2Jurisdiction

	VideoStatus      = v1.VideoStatus
	UploadProcessing = v1.UploadProcessing
	VideoVisibility  = v1.VideoVisibility
	GuidePageSetting = v1.GuidePageSetting

	MembershipStatus = v1.MembershipStatus
	UserStatus       = v1.UserStatus

	AppStatus = v1.AppStatus

	StorageEventSource = v1.StorageEventSource
	StorageEventStatus = v1.StorageEventStatus

	ImportStatus      = v1.ImportStatus
	ImportPauseReason = v1.ImportPauseReason
	ImportItemStatus  = v1.ImportItemStatus
	ImportSourceType  = v1.ImportSourceType

	VideoTextTrackStatus = v1.VideoTextTrackStatus

	InvoiceStatus      = v1.InvoiceStatus
	InvoiceLineType    = v1.InvoiceLineType
	PaymentMethodState = v1.PaymentMethodState
	BillingStanding    = v1.BillingStanding

	TrustTier               = v1.TrustTier
	ExposureThresholdSource = v1.ExposureThresholdSource
	BillingTreatment        = v1.BillingTreatment
	DunningStage            = v1.DunningStage
)

// JobStatus values.
const (
	JobStatusUnspecified          = v1.JobStatus_JOB_STATUS_UNSPECIFIED
	JobStatusPending              = v1.JobStatus_JOB_STATUS_PENDING
	JobStatusProbing              = v1.JobStatus_JOB_STATUS_PROBING
	JobStatusProcessing           = v1.JobStatus_JOB_STATUS_PROCESSING
	JobStatusCompleted            = v1.JobStatus_JOB_STATUS_COMPLETED
	JobStatusFailed               = v1.JobStatus_JOB_STATUS_FAILED
	JobStatusCanceled             = v1.JobStatus_JOB_STATUS_CANCELED
	JobStatusPartial              = v1.JobStatus_JOB_STATUS_PARTIAL
	JobStatusAwaitingConfirmation = v1.JobStatus_JOB_STATUS_AWAITING_CONFIRMATION
)

// JobPriority values.
const (
	JobPriorityEconomy  = v1.JobPriority_JOB_PRIORITY_ECONOMY
	JobPriorityStandard = v1.JobPriority_JOB_PRIORITY_STANDARD
	JobPriorityPremium  = v1.JobPriority_JOB_PRIORITY_PREMIUM
)

// JobCostLineType values. MinimumCharge is the top-up the per-job floor added
// on top of the renditions; Adjustment carries any difference between the
// itemized lines and the stored total, and may be negative.
const (
	JobCostLineTypeUnspecified   = v1.JobCostLineType_JOB_COST_LINE_TYPE_UNSPECIFIED
	JobCostLineTypeOutput        = v1.JobCostLineType_JOB_COST_LINE_TYPE_OUTPUT
	JobCostLineTypeMinimumCharge = v1.JobCostLineType_JOB_COST_LINE_TYPE_MINIMUM_CHARGE
	JobCostLineTypeFee           = v1.JobCostLineType_JOB_COST_LINE_TYPE_FEE
	JobCostLineTypeAdjustment    = v1.JobCostLineType_JOB_COST_LINE_TYPE_ADJUSTMENT
)

// OutputStatus values.
const (
	OutputStatusPending    = v1.OutputStatus_OUTPUT_STATUS_PENDING
	OutputStatusProcessing = v1.OutputStatus_OUTPUT_STATUS_PROCESSING
	OutputStatusCompleted  = v1.OutputStatus_OUTPUT_STATUS_COMPLETED
	OutputStatusFailed     = v1.OutputStatus_OUTPUT_STATUS_FAILED
	OutputStatusCanceled   = v1.OutputStatus_OUTPUT_STATUS_CANCELED
)

// OutputFormat values.
const (
	OutputFormatMP4      = v1.OutputFormat_OUTPUT_FORMAT_MP4
	OutputFormatWebM     = v1.OutputFormat_OUTPUT_FORMAT_WEBM
	OutputFormatMKV      = v1.OutputFormat_OUTPUT_FORMAT_MKV
	OutputFormatMOV      = v1.OutputFormat_OUTPUT_FORMAT_MOV
	OutputFormatHLS      = v1.OutputFormat_OUTPUT_FORMAT_HLS
	OutputFormatDASH     = v1.OutputFormat_OUTPUT_FORMAT_DASH
	OutputFormatAdaptive = v1.OutputFormat_OUTPUT_FORMAT_ADAPTIVE
)

// VideoCodec values.
const (
	VideoCodecH264 = v1.VideoCodec_VIDEO_CODEC_H264
	VideoCodecH265 = v1.VideoCodec_VIDEO_CODEC_H265
	VideoCodecVP9  = v1.VideoCodec_VIDEO_CODEC_VP9
	VideoCodecAV1  = v1.VideoCodec_VIDEO_CODEC_AV1
)

// AudioCodec values.
const (
	AudioCodecAAC  = v1.AudioCodec_AUDIO_CODEC_AAC
	AudioCodecOpus = v1.AudioCodec_AUDIO_CODEC_OPUS
	AudioCodecMP3  = v1.AudioCodec_AUDIO_CODEC_MP3
)

// Container values.
const (
	ContainerMP4  = v1.Container_CONTAINER_MP4
	ContainerWebM = v1.Container_CONTAINER_WEBM
	ContainerMKV  = v1.Container_CONTAINER_MKV
	ContainerTS   = v1.Container_CONTAINER_TS
	ContainerMOV  = v1.Container_CONTAINER_MOV
)

// Resolution values.
const (
	Resolution480P  = v1.Resolution_RESOLUTION_480P
	Resolution720P  = v1.Resolution_RESOLUTION_720P
	Resolution1080P = v1.Resolution_RESOLUTION_1080P
	Resolution1440P = v1.Resolution_RESOLUTION_1440P
	Resolution2160P = v1.Resolution_RESOLUTION_2160P
	Resolution4320P = v1.Resolution_RESOLUTION_4320P
)

// QualityTier values.
const (
	QualityTierEconomy  = v1.QualityTier_QUALITY_TIER_ECONOMY
	QualityTierStandard = v1.QualityTier_QUALITY_TIER_STANDARD
	QualityTierPremium  = v1.QualityTier_QUALITY_TIER_PREMIUM
)

// ContentType values (encoder hint — what kind of source you're feeding it).
const (
	ContentTypeFilm       = v1.ContentType_CONTENT_TYPE_FILM
	ContentTypeAnimation  = v1.ContentType_CONTENT_TYPE_ANIMATION
	ContentTypeGrain      = v1.ContentType_CONTENT_TYPE_GRAIN
	ContentTypeGaming     = v1.ContentType_CONTENT_TYPE_GAMING
	ContentTypeSports     = v1.ContentType_CONTENT_TYPE_SPORTS
	ContentTypeStillImage = v1.ContentType_CONTENT_TYPE_STILLIMAGE
)

// DeliveryFormat values.
const (
	DeliveryFormatProgressive = v1.DeliveryFormat_DELIVERY_FORMAT_PROGRESSIVE
	DeliveryFormatHLS         = v1.DeliveryFormat_DELIVERY_FORMAT_HLS
	DeliveryFormatDASH        = v1.DeliveryFormat_DELIVERY_FORMAT_DASH
	DeliveryFormatCMAF        = v1.DeliveryFormat_DELIVERY_FORMAT_CMAF
)

// BitrateMode values.
const (
	BitrateModeCRF = v1.BitrateMode_BITRATE_MODE_CRF
	BitrateModeCBR = v1.BitrateMode_BITRATE_MODE_CBR
	BitrateModeVBR = v1.BitrateMode_BITRATE_MODE_VBR
)

// WatchEventType values.
const (
	WatchEventSnapshot     = v1.WatchEventType_WATCH_EVENT_TYPE_SNAPSHOT
	WatchEventProgress     = v1.WatchEventType_WATCH_EVENT_TYPE_PROGRESS
	WatchEventStatusChange = v1.WatchEventType_WATCH_EVENT_TYPE_STATUS_CHANGE
	WatchEventCompleted    = v1.WatchEventType_WATCH_EVENT_TYPE_COMPLETED
	WatchEventHeartbeat    = v1.WatchEventType_WATCH_EVENT_TYPE_HEARTBEAT
)

// DRMSystem values.
const (
	DRMSystemWidevine  = v1.DRMSystem_DRM_SYSTEM_WIDEVINE
	DRMSystemFairPlay  = v1.DRMSystem_DRM_SYSTEM_FAIRPLAY
	DRMSystemPlayReady = v1.DRMSystem_DRM_SYSTEM_PLAYREADY
)

// EncryptionScheme values.
const (
	EncryptionSchemeCENC = v1.EncryptionScheme_ENCRYPTION_SCHEME_CENC
	EncryptionSchemeCBCS = v1.EncryptionScheme_ENCRYPTION_SCHEME_CBCS
)

// HDRFormat values.
const (
	HDRFormatHDR10        = v1.HDRFormat_HDR_FORMAT_HDR10
	HDRFormatHDR10Plus    = v1.HDRFormat_HDR_FORMAT_HDR10_PLUS
	HDRFormatHLG          = v1.HDRFormat_HDR_FORMAT_HLG
	HDRFormatDolbyVision5 = v1.HDRFormat_HDR_FORMAT_DOLBY_VISION_5
	HDRFormatDolbyVision8 = v1.HDRFormat_HDR_FORMAT_DOLBY_VISION_8
)

// HDRMode values.
const (
	HDRModePassthrough = v1.HDRMode_HDR_MODE_PASSTHROUGH
	HDRModeTonemap     = v1.HDRMode_HDR_MODE_TONEMAP
	HDRModeForce       = v1.HDRMode_HDR_MODE_FORCE
)

// ToneMapping values.
const (
	ToneMappingReinhard = v1.ToneMapping_TONE_MAPPING_REINHARD
	ToneMappingHable    = v1.ToneMapping_TONE_MAPPING_HABLE
	ToneMappingBT2390   = v1.ToneMapping_TONE_MAPPING_BT2390
	ToneMappingMobius   = v1.ToneMapping_TONE_MAPPING_MOBIUS
)

// ContentAwareMode values.
const (
	ContentAwareModePerTitle = v1.ContentAwareMode_CONTENT_AWARE_MODE_PER_TITLE
	ContentAwareModeAutoABR  = v1.ContentAwareMode_CONTENT_AWARE_MODE_AUTO_ABR
)

// SubtitleOperation values.
const (
	SubtitleOpPassthrough = v1.SubtitleOperation_SUBTITLE_OPERATION_PASSTHROUGH
	SubtitleOpConvert     = v1.SubtitleOperation_SUBTITLE_OPERATION_CONVERT
	SubtitleOpBurnIn      = v1.SubtitleOperation_SUBTITLE_OPERATION_BURN_IN
	SubtitleOpExtract     = v1.SubtitleOperation_SUBTITLE_OPERATION_EXTRACT
	SubtitleOpGenerate    = v1.SubtitleOperation_SUBTITLE_OPERATION_GENERATE
)

// SubtitleFormat values.
const (
	SubtitleFormatSRT    = v1.SubtitleFormat_SUBTITLE_FORMAT_SRT
	SubtitleFormatWebVTT = v1.SubtitleFormat_SUBTITLE_FORMAT_WEBVTT
	SubtitleFormatTTML   = v1.SubtitleFormat_SUBTITLE_FORMAT_TTML
	SubtitleFormatASS    = v1.SubtitleFormat_SUBTITLE_FORMAT_ASS
)

// TranscriptStyle values. Clean (the default) removes fillers, stutters and
// immediate repetitions without changing any word; literal is true verbatim.
const (
	TranscriptStyleUnspecified = v1.TranscriptStyle_TRANSCRIPT_STYLE_UNSPECIFIED
	TranscriptStyleClean       = v1.TranscriptStyle_TRANSCRIPT_STYLE_CLEAN
	TranscriptStyleLiteral     = v1.TranscriptStyle_TRANSCRIPT_STYLE_LITERAL
)

// TranscriptFormat values — the rendition formats a generate track produces.
const (
	TranscriptFormatUnspecified = v1.TranscriptFormat_TRANSCRIPT_FORMAT_UNSPECIFIED
	TranscriptFormatJSON        = v1.TranscriptFormat_TRANSCRIPT_FORMAT_JSON
	TranscriptFormatTXT         = v1.TranscriptFormat_TRANSCRIPT_FORMAT_TXT
	TranscriptFormatMD          = v1.TranscriptFormat_TRANSCRIPT_FORMAT_MD
)

// InsightsStatus values.
const (
	InsightsStatusUnspecified = v1.InsightsStatus_INSIGHTS_STATUS_UNSPECIFIED
	InsightsStatusPending     = v1.InsightsStatus_INSIGHTS_STATUS_PENDING
	InsightsStatusReady       = v1.InsightsStatus_INSIGHTS_STATUS_READY
	InsightsStatusFailed      = v1.InsightsStatus_INSIGHTS_STATUS_FAILED
)

// InsightsSource values. Job: requested on a captions job (fees on Job.Fees).
// Video: requested with Videos.GenerateInsights on a hosted video's existing
// captions (price on TranscriptInsights.FeeEur).
const (
	InsightsSourceUnspecified = v1.InsightsSource_INSIGHTS_SOURCE_UNSPECIFIED
	InsightsSourceJob         = v1.InsightsSource_INSIGHTS_SOURCE_JOB
	InsightsSourceVideo       = v1.InsightsSource_INSIGHTS_SOURCE_VIDEO
)

// FreeTrialStatus values.
const (
	FreeTrialStatusUnspecified = v1.FreeTrialStatus_FREE_TRIAL_STATUS_UNSPECIFIED
	FreeTrialStatusAvailable   = v1.FreeTrialStatus_FREE_TRIAL_STATUS_AVAILABLE
	FreeTrialStatusUsed        = v1.FreeTrialStatus_FREE_TRIAL_STATUS_USED
	FreeTrialStatusUnavailable = v1.FreeTrialStatus_FREE_TRIAL_STATUS_UNAVAILABLE
)

// FreeTrialUnavailableReason values.
const (
	FreeTrialUnavailableReasonUnspecified      = v1.FreeTrialUnavailableReason_FREE_TRIAL_UNAVAILABLE_REASON_UNSPECIFIED
	FreeTrialUnavailableReasonDisabled         = v1.FreeTrialUnavailableReason_FREE_TRIAL_UNAVAILABLE_REASON_DISABLED
	FreeTrialUnavailableReasonEmailNotVerified = v1.FreeTrialUnavailableReason_FREE_TRIAL_UNAVAILABLE_REASON_EMAIL_NOT_VERIFIED
	FreeTrialUnavailableReasonUserRequired     = v1.FreeTrialUnavailableReason_FREE_TRIAL_UNAVAILABLE_REASON_USER_REQUIRED
	FreeTrialUnavailableReasonDailyLimit       = v1.FreeTrialUnavailableReason_FREE_TRIAL_UNAVAILABLE_REASON_DAILY_LIMIT
)

// CueStylePreset values. Compact: one line of up to 42 characters, at most 4s
// on screen. Standard (the default): up to two lines of 42 characters, at most
// 7s. Long: up to two lines of 50 characters, at most 8s.
const (
	CueStylePresetUnspecified = v1.CueStylePreset_CUE_STYLE_PRESET_UNSPECIFIED
	CueStylePresetCompact     = v1.CueStylePreset_CUE_STYLE_PRESET_COMPACT
	CueStylePresetStandard    = v1.CueStylePreset_CUE_STYLE_PRESET_STANDARD
	CueStylePresetLong        = v1.CueStylePreset_CUE_STYLE_PRESET_LONG
)

// VideoHighlightStatus values. Pending: its clip job is queued or rendering.
// Ready: PlaybackUrl and PosterUrl are available. Failed: ErrorCode says why.
const (
	VideoHighlightStatusUnspecified = v1.VideoHighlightStatus_VIDEO_HIGHLIGHT_STATUS_UNSPECIFIED
	VideoHighlightStatusPending     = v1.VideoHighlightStatus_VIDEO_HIGHLIGHT_STATUS_PENDING
	VideoHighlightStatusReady       = v1.VideoHighlightStatus_VIDEO_HIGHLIGHT_STATUS_READY
	VideoHighlightStatusFailed      = v1.VideoHighlightStatus_VIDEO_HIGHLIGHT_STATUS_FAILED
)

// WatermarkAnchor values. The relative-placement anchor region a watermark is
// aligned to; wire form is lowercase (e.g. "bottom_right"). Unspecified is
// treated as bottom_right server-side.
const (
	WatermarkAnchorUnspecified  = v1.WatermarkAnchor_WATERMARK_ANCHOR_UNSPECIFIED
	WatermarkAnchorTopLeft      = v1.WatermarkAnchor_WATERMARK_ANCHOR_TOP_LEFT
	WatermarkAnchorTopCenter    = v1.WatermarkAnchor_WATERMARK_ANCHOR_TOP_CENTER
	WatermarkAnchorTopRight     = v1.WatermarkAnchor_WATERMARK_ANCHOR_TOP_RIGHT
	WatermarkAnchorMiddleLeft   = v1.WatermarkAnchor_WATERMARK_ANCHOR_MIDDLE_LEFT
	WatermarkAnchorMiddleCenter = v1.WatermarkAnchor_WATERMARK_ANCHOR_MIDDLE_CENTER
	WatermarkAnchorMiddleRight  = v1.WatermarkAnchor_WATERMARK_ANCHOR_MIDDLE_RIGHT
	WatermarkAnchorBottomLeft   = v1.WatermarkAnchor_WATERMARK_ANCHOR_BOTTOM_LEFT
	WatermarkAnchorBottomCenter = v1.WatermarkAnchor_WATERMARK_ANCHOR_BOTTOM_CENTER
	WatermarkAnchorBottomRight  = v1.WatermarkAnchor_WATERMARK_ANCHOR_BOTTOM_RIGHT
)

// ThumbnailMode values.
const (
	ThumbnailModeSingle     = v1.ThumbnailMode_THUMBNAIL_MODE_SINGLE
	ThumbnailModeInterval   = v1.ThumbnailMode_THUMBNAIL_MODE_INTERVAL
	ThumbnailModeSprite     = v1.ThumbnailMode_THUMBNAIL_MODE_SPRITE
	ThumbnailModeTimestamps = v1.ThumbnailMode_THUMBNAIL_MODE_TIMESTAMPS
	ThumbnailModeAnimated   = v1.ThumbnailMode_THUMBNAIL_MODE_ANIMATED
)

// ThumbnailFormat values.
const (
	ThumbnailFormatJPEG = v1.ThumbnailFormat_THUMBNAIL_FORMAT_JPEG
	ThumbnailFormatPNG  = v1.ThumbnailFormat_THUMBNAIL_FORMAT_PNG
	ThumbnailFormatWebP = v1.ThumbnailFormat_THUMBNAIL_FORMAT_WEBP
)

// HLSSegmentFormat values.
const (
	HLSSegmentFMP4 = v1.HLSSegmentFormat_HLS_SEGMENT_FORMAT_FMP4
	HLSSegmentTS   = v1.HLSSegmentFormat_HLS_SEGMENT_FORMAT_TS
)

// HLSPlaylistType values.
const (
	HLSPlaylistVOD   = v1.HLSPlaylistType_HLS_PLAYLIST_TYPE_VOD
	HLSPlaylistEvent = v1.HLSPlaylistType_HLS_PLAYLIST_TYPE_EVENT
)

// GOPAlignmentMode values.
const (
	GOPAlignmentAligned = v1.GOPAlignmentMode_GOP_ALIGNMENT_MODE_ALIGNED
	GOPAlignmentFixed   = v1.GOPAlignmentMode_GOP_ALIGNMENT_MODE_FIXED
)

// OriginProvider values.
const (
	OriginProviderGCS         = v1.OriginProvider_ORIGIN_PROVIDER_GCS
	OriginProviderS3          = v1.OriginProvider_ORIGIN_PROVIDER_S3
	OriginProviderHTTP        = v1.OriginProvider_ORIGIN_PROVIDER_HTTP
	OriginProviderTranscodely = v1.OriginProvider_ORIGIN_PROVIDER_TRANSCODELY
	OriginProviderR2          = v1.OriginProvider_ORIGIN_PROVIDER_R2
)

// OriginPermission values.
const (
	OriginPermissionRead  = v1.OriginPermission_ORIGIN_PERMISSION_READ
	OriginPermissionWrite = v1.OriginPermission_ORIGIN_PERMISSION_WRITE
)

// OriginStatus values.
const (
	OriginStatusActive   = v1.OriginStatus_ORIGIN_STATUS_ACTIVE
	OriginStatusFailed   = v1.OriginStatus_ORIGIN_STATUS_FAILED
	OriginStatusArchived = v1.OriginStatus_ORIGIN_STATUS_ARCHIVED
)

// R2Jurisdiction values. Cloudflare R2 data-residency locations; only valid
// together with an account ID (the endpoint form selects jurisdiction via the
// URL instead).
const (
	R2JurisdictionDefault = v1.R2Jurisdiction_R2_JURISDICTION_DEFAULT
	R2JurisdictionEU      = v1.R2Jurisdiction_R2_JURISDICTION_EU
	R2JurisdictionFedRAMP = v1.R2Jurisdiction_R2_JURISDICTION_FEDRAMP
)

// VideoStatus values.
const (
	VideoStatusUploading  = v1.VideoStatus_VIDEO_STATUS_UPLOADING
	VideoStatusProcessing = v1.VideoStatus_VIDEO_STATUS_PROCESSING
	VideoStatusReady      = v1.VideoStatus_VIDEO_STATUS_READY
	VideoStatusError      = v1.VideoStatus_VIDEO_STATUS_ERROR
	VideoStatusArchived   = v1.VideoStatus_VIDEO_STATUS_ARCHIVED
	VideoStatusDeleted    = v1.VideoStatus_VIDEO_STATUS_DELETED
	VideoStatusUploaded   = v1.VideoStatus_VIDEO_STATUS_UPLOADED
)

// VideoVisibility values.
const (
	VideoVisibilityPublic   = v1.VideoVisibility_VIDEO_VISIBILITY_PUBLIC
	VideoVisibilityUnlisted = v1.VideoVisibility_VIDEO_VISIBILITY_UNLISTED
	VideoVisibilityPrivate  = v1.VideoVisibility_VIDEO_VISIBILITY_PRIVATE
)

// GuidePageSetting values: a video's own guide page setting (Video.GuidePage,
// VideoUpdateParams.GuidePage). Default follows the app's
// HostingConfig.GuidePagesEnabled; On and Off pin it. Video.GuidePageEnabled
// is the resulting effective value, and is absent in webhook payloads (read
// GuidePage there, or call Videos.Get). Unspecified is never returned and is
// rejected on update.
const (
	GuidePageSettingUnspecified = v1.GuidePageSetting_GUIDE_PAGE_SETTING_UNSPECIFIED
	GuidePageSettingDefault     = v1.GuidePageSetting_GUIDE_PAGE_SETTING_DEFAULT
	GuidePageSettingOn          = v1.GuidePageSetting_GUIDE_PAGE_SETTING_ON
	GuidePageSettingOff         = v1.GuidePageSetting_GUIDE_PAGE_SETTING_OFF
)

// MembershipStatus values. Used to filter [MembershipListParams].Status.
const (
	MembershipStatusUnspecified = v1.MembershipStatus_MEMBERSHIP_STATUS_UNSPECIFIED
	MembershipStatusActive      = v1.MembershipStatus_MEMBERSHIP_STATUS_ACTIVE
	MembershipStatusInvited     = v1.MembershipStatus_MEMBERSHIP_STATUS_INVITED
	MembershipStatusSuspended   = v1.MembershipStatus_MEMBERSHIP_STATUS_SUSPENDED
)

// UserStatus values. Used to filter [UserListParams].Status.
const (
	UserStatusUnspecified = v1.UserStatus_USER_STATUS_UNSPECIFIED
	UserStatusActive      = v1.UserStatus_USER_STATUS_ACTIVE
	UserStatusSuspended   = v1.UserStatus_USER_STATUS_SUSPENDED
	UserStatusDeleted     = v1.UserStatus_USER_STATUS_DELETED
)

// AppStatus values. Suspended is a reversible platform-admin cutoff: API keys
// scoped to the app are rejected with 403 until it is active again, but none of
// the app's resources are removed. Archived is the terminal state.
const (
	AppStatusUnspecified = v1.AppStatus_APP_STATUS_UNSPECIFIED
	AppStatusActive      = v1.AppStatus_APP_STATUS_ACTIVE
	AppStatusArchived    = v1.AppStatus_APP_STATUS_ARCHIVED
	AppStatusSuspended   = v1.AppStatus_APP_STATUS_SUSPENDED
)

// InvoiceStatus values. Draft appears only on the upcoming invoice; ListInvoices
// returns open and later states.
const (
	InvoiceStatusUnspecified   = v1.InvoiceStatus_INVOICE_STATUS_UNSPECIFIED
	InvoiceStatusDraft         = v1.InvoiceStatus_INVOICE_STATUS_DRAFT
	InvoiceStatusOpen          = v1.InvoiceStatus_INVOICE_STATUS_OPEN
	InvoiceStatusPaid          = v1.InvoiceStatus_INVOICE_STATUS_PAID
	InvoiceStatusVoid          = v1.InvoiceStatus_INVOICE_STATUS_VOID
	InvoiceStatusUncollectible = v1.InvoiceStatus_INVOICE_STATUS_UNCOLLECTIBLE
)

// InvoiceLineType values. Adjustment carries the residue that reconciles the
// itemized lines with the amount charged, and is routinely negative.
const (
	InvoiceLineTypeUnspecified = v1.InvoiceLineType_INVOICE_LINE_TYPE_UNSPECIFIED
	InvoiceLineTypeUsage       = v1.InvoiceLineType_INVOICE_LINE_TYPE_USAGE
	InvoiceLineTypeFee         = v1.InvoiceLineType_INVOICE_LINE_TYPE_FEE
	InvoiceLineTypeMinCharge   = v1.InvoiceLineType_INVOICE_LINE_TYPE_MIN_CHARGE
	InvoiceLineTypeAdjustment  = v1.InvoiceLineType_INVOICE_LINE_TYPE_ADJUSTMENT
)

// PaymentMethodState values. OnFile means the payment provider holds a method
// it can charge — including a method whose card metadata it declines to expose.
const (
	PaymentMethodStateUnspecified = v1.PaymentMethodState_PAYMENT_METHOD_STATE_UNSPECIFIED
	PaymentMethodStateNone        = v1.PaymentMethodState_PAYMENT_METHOD_STATE_NONE
	PaymentMethodStateOnFile      = v1.PaymentMethodState_PAYMENT_METHOD_STATE_ON_FILE
)

// BillingStanding values. Derived from the organization's billing facts, never
// assigned — there is no API to set one. Free and Delinquent both resolve usage
// limits to the free tier's, but Delinquent still bills; neither is a
// suspension. An organization exempt from the payment-method requirement always
// reports Active.
const (
	BillingStandingUnspecified = v1.BillingStanding_BILLING_STANDING_UNSPECIFIED
	BillingStandingFree        = v1.BillingStanding_BILLING_STANDING_FREE
	BillingStandingActive      = v1.BillingStanding_BILLING_STANDING_ACTIVE
	BillingStandingGrace       = v1.BillingStanding_BILLING_STANDING_GRACE
	BillingStandingDelinquent  = v1.BillingStanding_BILLING_STANDING_DELINQUENT
)

// TrustTier values. Derived from how many statements the organization has paid,
// never assigned, and it only ever moves upward. Proven imposes no threshold of
// its own — the account falls through to whatever ceiling its plan sets, which
// for most is none.
const (
	TrustTierUnspecified = v1.TrustTier_TRUST_TIER_UNSPECIFIED
	TrustTierNew         = v1.TrustTier_TRUST_TIER_NEW
	TrustTierEstablished = v1.TrustTier_TRUST_TIER_ESTABLISHED
	TrustTierProven      = v1.TrustTier_TRUST_TIER_PROVEN
)

// ExposureThresholdSource values — which rung supplied
// OutstandingBalance.ThresholdCents. OrgPlan joins by MINIMUM, so a plan can
// only tighten what the tier or an operator allowed. Unbounded means no
// threshold applies: no reminders, and admission is never refused for this
// reason.
const (
	ExposureThresholdSourceUnspecified     = v1.ExposureThresholdSource_EXPOSURE_THRESHOLD_SOURCE_UNSPECIFIED
	ExposureThresholdSourceOverride        = v1.ExposureThresholdSource_EXPOSURE_THRESHOLD_SOURCE_OVERRIDE
	ExposureThresholdSourceTrustTier       = v1.ExposureThresholdSource_EXPOSURE_THRESHOLD_SOURCE_TRUST_TIER
	ExposureThresholdSourceOrgPlan         = v1.ExposureThresholdSource_EXPOSURE_THRESHOLD_SOURCE_ORG_PLAN
	ExposureThresholdSourcePlatformDefault = v1.ExposureThresholdSource_EXPOSURE_THRESHOLD_SOURCE_PLATFORM_DEFAULT
	ExposureThresholdSourceUnbounded       = v1.ExposureThresholdSource_EXPOSURE_THRESHOLD_SOURCE_UNBOUNDED
)

// BillingTreatment values — how automation may treat an organization. Assigned
// by an operator, never derived, and orthogonal to [BillingStanding]: a trusted
// org can report Delinquent and still be untouched by every automated path.
//
// Admin surfaces only. Organization.BillingTreatment is not populated for
// customer-facing reads.
const (
	BillingTreatmentUnspecified = v1.BillingTreatment_BILLING_TREATMENT_UNSPECIFIED
	BillingTreatmentNormal      = v1.BillingTreatment_BILLING_TREATMENT_NORMAL
	BillingTreatmentTrusted     = v1.BillingTreatment_BILLING_TREATMENT_TRUSTED
	BillingTreatmentExempt      = v1.BillingTreatment_BILLING_TREATMENT_EXEMPT
)

// DunningStage values — how far the consequences of an unpaid statement have
// progressed. Not a fifth [BillingStanding]: standing is payment health, this
// is what was done about it. SoftLimited refuses NEW jobs while queued work
// finishes and playback keeps serving; Suspended stops API keys and public
// playback but leaves dashboard reads and Cancel open.
//
// Admin surfaces only in this release.
const (
	DunningStageUnspecified    = v1.DunningStage_DUNNING_STAGE_UNSPECIFIED
	DunningStageNone           = v1.DunningStage_DUNNING_STAGE_NONE
	DunningStagePastDue        = v1.DunningStage_DUNNING_STAGE_PAST_DUE
	DunningStageWarned         = v1.DunningStage_DUNNING_STAGE_WARNED
	DunningStageSoftLimited    = v1.DunningStage_DUNNING_STAGE_SOFT_LIMITED
	DunningStageSuspended      = v1.DunningStage_DUNNING_STAGE_SUSPENDED
	DunningStageDeletionWarned = v1.DunningStage_DUNNING_STAGE_DELETION_WARNED
	DunningStageWrittenOff     = v1.DunningStage_DUNNING_STAGE_WRITTEN_OFF
)

// StorageEventSource values — which provider shape a delivery arrived in.
// Detected from the payload; you never declare it.
const (
	StorageEventSourceUnspecified = v1.StorageEventSource_STORAGE_EVENT_SOURCE_UNSPECIFIED
	StorageEventSourceS3SNS       = v1.StorageEventSource_STORAGE_EVENT_SOURCE_S3_SNS
	StorageEventSourceGCSPubSub   = v1.StorageEventSource_STORAGE_EVENT_SOURCE_GCS_PUBSUB
	StorageEventSourceSupabase    = v1.StorageEventSource_STORAGE_EVENT_SOURCE_SUPABASE
	StorageEventSourceGeneric     = v1.StorageEventSource_STORAGE_EVENT_SOURCE_GENERIC
)

// StorageEventStatus values — what happened to a delivery. Skipped is a
// deliberate no-op (the filters missed, the rule was paused, the object was
// already ingested) and Failed is a refusal that will not be retried; both
// carry a slug in StorageEvent.GetReason(), and both can be re-queued with
// [IngestRules.ReplayEvent].
const (
	StorageEventStatusUnspecified = v1.StorageEventStatus_STORAGE_EVENT_STATUS_UNSPECIFIED
	StorageEventStatusReceived    = v1.StorageEventStatus_STORAGE_EVENT_STATUS_RECEIVED
	StorageEventStatusMatched     = v1.StorageEventStatus_STORAGE_EVENT_STATUS_MATCHED
	StorageEventStatusSkipped     = v1.StorageEventStatus_STORAGE_EVENT_STATUS_SKIPPED
	StorageEventStatusCreated     = v1.StorageEventStatus_STORAGE_EVENT_STATUS_CREATED
	StorageEventStatusFailed      = v1.StorageEventStatus_STORAGE_EVENT_STATUS_FAILED
)

// ImportStatus values. Draft: created, items can be added, nothing fetched.
// Running: items are being dispatched. Paused: no new items are dispatched
// (Import.PauseReason says why); items already dispatched keep encoding.
// Completed and Canceled are final.
const (
	ImportStatusUnspecified = v1.ImportStatus_IMPORT_STATUS_UNSPECIFIED
	ImportStatusDraft       = v1.ImportStatus_IMPORT_STATUS_DRAFT
	ImportStatusRunning     = v1.ImportStatus_IMPORT_STATUS_RUNNING
	ImportStatusPaused      = v1.ImportStatus_IMPORT_STATUS_PAUSED
	ImportStatusCompleted   = v1.ImportStatus_IMPORT_STATUS_COMPLETED
	ImportStatusCanceled    = v1.ImportStatus_IMPORT_STATUS_CANCELED
)

// ImportPauseReason values — why an import is paused. SpendCapReached
// resumes when [Imports.Update] raises the cap; the others need the cause
// fixed (the app's spend limit, the account's billing, hosting) and then
// [Imports.Resume]. Manual is [Imports.Pause].
const (
	ImportPauseReasonUnspecified        = v1.ImportPauseReason_IMPORT_PAUSE_REASON_UNSPECIFIED
	ImportPauseReasonSpendCapReached    = v1.ImportPauseReason_IMPORT_PAUSE_REASON_SPEND_CAP_REACHED
	ImportPauseReasonSpendLimitReached  = v1.ImportPauseReason_IMPORT_PAUSE_REASON_SPEND_LIMIT_REACHED
	ImportPauseReasonBilling            = v1.ImportPauseReason_IMPORT_PAUSE_REASON_BILLING
	ImportPauseReasonHostingUnavailable = v1.ImportPauseReason_IMPORT_PAUSE_REASON_HOSTING_UNAVAILABLE
	ImportPauseReasonManual             = v1.ImportPauseReason_IMPORT_PAUSE_REASON_MANUAL
)

// ImportItemStatus values. Succeeded, Failed, Skipped (a duplicate
// ExternalId; DuplicateOfItemId names the holder) and Canceled are final. A
// failed item does not hold its ExternalId, so it can be retried in a new
// import.
const (
	ImportItemStatusUnspecified = v1.ImportItemStatus_IMPORT_ITEM_STATUS_UNSPECIFIED
	ImportItemStatusPending     = v1.ImportItemStatus_IMPORT_ITEM_STATUS_PENDING
	ImportItemStatusRunning     = v1.ImportItemStatus_IMPORT_ITEM_STATUS_RUNNING
	ImportItemStatusSucceeded   = v1.ImportItemStatus_IMPORT_ITEM_STATUS_SUCCEEDED
	ImportItemStatusFailed      = v1.ImportItemStatus_IMPORT_ITEM_STATUS_FAILED
	ImportItemStatusSkipped     = v1.ImportItemStatus_IMPORT_ITEM_STATUS_SKIPPED
	ImportItemStatusCanceled    = v1.ImportItemStatus_IMPORT_ITEM_STATUS_CANCELED
)

// ImportSourceType values. Only URLs (a list of source URLs in the request)
// is supported.
const (
	ImportSourceTypeUnspecified = v1.ImportSourceType_IMPORT_SOURCE_TYPE_UNSPECIFIED
	ImportSourceTypeURLs        = v1.ImportSourceType_IMPORT_SOURCE_TYPE_URLS
)

// VideoTextTrackStatus values. Every served track is Ready. Only a track
// attached with [Videos.CreateTextTrack] is ever Processing (its uploaded
// file is awaited) or Failed (its file was refused; see
// VideoTextTrack.FailureMessage).
const (
	VideoTextTrackStatusUnspecified = v1.VideoTextTrackStatus_VIDEO_TEXT_TRACK_STATUS_UNSPECIFIED
	VideoTextTrackStatusProcessing  = v1.VideoTextTrackStatus_VIDEO_TEXT_TRACK_STATUS_PROCESSING
	VideoTextTrackStatusReady       = v1.VideoTextTrackStatus_VIDEO_TEXT_TRACK_STATUS_READY
	VideoTextTrackStatusFailed      = v1.VideoTextTrackStatus_VIDEO_TEXT_TRACK_STATUS_FAILED
)

// ---------- Protected playback: signing keys, tokens, viewer progress ----------

type (
	// PlaybackSigningKey is one of an app's playback signing keys (`psk_*`):
	// the id that goes in a playback token's kid header, its status (active,
	// expiring after a rotation, expired) and the last four characters of its
	// secret (SecretHint). The secret itself is never part of this message; it
	// is shown once, on [PlaybackSigningKeys.Create] and
	// [PlaybackSigningKeys.Rotate]. See [PlaybackSigningKeys].
	PlaybackSigningKey = v1.PlaybackSigningKey

	// Playback signing key requests and responses. Create and Rotate return
	// the whole response because it carries the one-time Secret; never log or
	// print those results (their String() includes the secret).
	PlaybackSigningKeyCreateParams = v1.CreatePlaybackSigningKeyRequest
	PlaybackSigningKeyCreateResult = v1.CreatePlaybackSigningKeyResponse
	PlaybackSigningKeyListParams   = v1.ListPlaybackSigningKeysRequest
	PlaybackSigningKeyListResult   = v1.ListPlaybackSigningKeysResponse
	PlaybackSigningKeyRotateParams = v1.RotatePlaybackSigningKeyRequest
	PlaybackSigningKeyRotateResult = v1.RotatePlaybackSigningKeyResponse
	PlaybackSigningKeyDeleteParams = v1.DeletePlaybackSigningKeyRequest
	PlaybackSigningKeyDeleteResult = v1.DeletePlaybackSigningKeyResponse

	// VideoCreatePlaybackTokenResult carries a token minted by the API, its
	// expiry and the ready-to-embed PlayerUrl. The token is a credential:
	// never log it. To sign a token on your own server with no network call,
	// use [SignPlaybackToken].
	VideoCreatePlaybackTokenParams = v1.CreatePlaybackTokenRequest
	VideoCreatePlaybackTokenResult = v1.CreatePlaybackTokenResponse

	// ViewerProgress is how much of one video one viewer has played: the
	// resume position, PlayedSeconds, PercentPlayed, and whether it crossed
	// CompleteThreshold (Completed). Recorded only for player pages opened
	// with a playback token that carries a viewer id. ViewerProgressSummary
	// and VideoProgressSummary are the roll-up of
	// [Videos.SummarizeViewerProgress]; ProgressExport is a CSV export of
	// progress records ([Videos.CreateProgressExport]).
	ViewerProgress        = v1.ViewerProgress
	ViewerProgressSummary = v1.ViewerProgressSummary
	VideoProgressSummary  = v1.VideoProgressSummary
	ProgressExport        = v1.ProgressExport

	VideoGetViewerProgressParams       = v1.GetViewerProgressRequest
	VideoGetViewerProgressResult       = v1.GetViewerProgressResponse
	VideoListViewerProgressParams      = v1.ListViewerProgressRequest
	VideoListViewerProgressResult      = v1.ListViewerProgressResponse
	VideoDeleteViewerDataParams        = v1.DeleteViewerDataRequest
	VideoDeleteViewerDataResult        = v1.DeleteViewerDataResponse
	VideoSummarizeViewerProgressParams = v1.SummarizeViewerProgressRequest
	VideoSummarizeViewerProgressResult = v1.SummarizeViewerProgressResponse
	VideoCreateProgressExportParams    = v1.CreateProgressExportRequest
	VideoCreateProgressExportResult    = v1.CreateProgressExportResponse
	VideoGetProgressExportParams       = v1.GetProgressExportRequest
	VideoGetProgressExportResult       = v1.GetProgressExportResponse

	ProgressExportStatus = v1.ProgressExportStatus
)

// ProgressExportStatus values. Pending: the file is being built. Ready:
// [Videos.GetProgressExport] returns a DownloadUrl. Failed: FailureCode and
// FailureMessage say why. Expired: no download link is made any more, 7 days
// after the file was built, or earlier when [Videos.DeleteViewerData] erased
// a viewer it may hold or one of its videos was deleted.
const (
	ProgressExportStatusUnspecified = v1.ProgressExportStatus_PROGRESS_EXPORT_STATUS_UNSPECIFIED
	ProgressExportStatusPending     = v1.ProgressExportStatus_PROGRESS_EXPORT_STATUS_PENDING
	ProgressExportStatusReady       = v1.ProgressExportStatus_PROGRESS_EXPORT_STATUS_READY
	ProgressExportStatusFailed      = v1.ProgressExportStatus_PROGRESS_EXPORT_STATUS_FAILED
	ProgressExportStatusExpired     = v1.ProgressExportStatus_PROGRESS_EXPORT_STATUS_EXPIRED
)

// ---------- Source download, playback series, video list order ----------

type (
	// VideoGetSourceDownloadUrlResult is a short-lived bearer link to a
	// hosted video's original source file ([Videos.GetSourceDownloadUrl]).
	VideoGetSourceDownloadUrlResult = v1.GetSourceDownloadUrlResponse
	VideoGetPlaybackSeriesParams    = v1.GetPlaybackSeriesRequest
	VideoGetPlaybackSeriesResult    = v1.GetPlaybackSeriesResponse
	VideoStatsDay                   = v1.VideoStatsDay
	VideoStatsTotals                = v1.VideoStatsTotals

	// VideoListOrder is the order [Videos.List] returns videos in
	// (VideoListParams.OrderBy).
	VideoListOrder = v1.VideoListOrder
)

// VideoListOrder values. Unspecified is the same as CreatedAtDesc (newest
// first). TitleAsc sorts A to Z ignoring case, untitled videos last.
// DurationDesc puts the longest first, videos with no duration yet last.
// SizeDesc puts the largest stored renditions first. Ties break on the video
// id, so paging never skips or repeats a video.
const (
	VideoListOrderUnspecified   = v1.VideoListOrder_VIDEO_LIST_ORDER_UNSPECIFIED
	VideoListOrderCreatedAtDesc = v1.VideoListOrder_VIDEO_LIST_ORDER_CREATED_AT_DESC
	VideoListOrderTitleAsc      = v1.VideoListOrder_VIDEO_LIST_ORDER_TITLE_ASC
	VideoListOrderDurationDesc  = v1.VideoListOrder_VIDEO_LIST_ORDER_DURATION_DESC
	VideoListOrderSizeDesc      = v1.VideoListOrder_VIDEO_LIST_ORDER_SIZE_DESC
)

// UploadProcessing values: what happens when an upload completes
// (UploadCreateParams.Processing, MultipartCreateParams.Processing).
// Unspecified is the same as Auto: the video is encoded for playback and moves
// to "processing", then "ready". None stores the source file and encodes
// nothing: the video settles in status "uploaded" (VideoStatusUploaded) and is
// used as the input of jobs you create yourself (JobCreateParams.InputVideoId).
// Its stored source follows the app's source retention, capped at the
// platform's default (currently 7 days), and is then deleted unless it is
// pinned (SourcePinned), which is billed as a retained source.
const (
	UploadProcessingUnspecified = v1.UploadProcessing_UPLOAD_PROCESSING_UNSPECIFIED
	UploadProcessingAuto        = v1.UploadProcessing_UPLOAD_PROCESSING_AUTO
	UploadProcessingNone        = v1.UploadProcessing_UPLOAD_PROCESSING_NONE
)

// ---------- Output download ----------

type (
	// JobGetOutputDownloadUrlResult is a short-lived bearer link to one
	// completed single-file output of a job ([Jobs.GetOutputDownloadUrl]).
	JobGetOutputDownloadUrlResult = v1.GetOutputDownloadUrlResponse
)

// ---------- Video truncation, app limits ----------

type (
	// VideoTruncation is set on Video.Truncation when only the beginning of
	// the source was processed because the source was longer than a limit
	// (today: the free tier's output-duration limit). Absent when the whole
	// source was processed.
	VideoTruncation       = v1.VideoTruncation
	VideoTruncationReason = v1.VideoTruncationReason

	// AppEffectiveLimits are the job-shape limits in force for an app right
	// now: the longest output, the allowed quality tiers, and whether these
	// are the free tier's. Read them with [Apps.GetEffectiveLimits].
	AppEffectiveLimits = v1.AppEffectiveLimits

	// AppGetResult is the whole GetApp answer: the App and its
	// EffectiveLimits. [Apps.Get] returns the App alone.
	AppGetParams = v1.GetAppRequest
	AppGetResult = v1.GetAppResponse
)

// VideoTruncationReason values. FreeTierLimit: the free tier's
// output-duration limit, which applies while the organization has no usable
// payment method. The video stays shortened; add a payment method and upload
// the file again to get all of it.
const (
	VideoTruncationReasonUnspecified   = v1.VideoTruncationReason_VIDEO_TRUNCATION_REASON_UNSPECIFIED
	VideoTruncationReasonFreeTierLimit = v1.VideoTruncationReason_VIDEO_TRUNCATION_REASON_FREE_TIER_LIMIT
)

// ---------- Imports from a source library (Vimeo: not available yet) ----------

type (
	// VimeoImportSource is a Vimeo library as an import source
	// (ImportSource.Vimeo). Not available yet: every request with a vimeo
	// source is refused with invalid_argument, code parameter_unsupported.
	// AccessToken is a secret: write-only, never returned, never log it.
	VimeoImportSource = v1.VimeoImportSource

	// ImportSourceFile is which file of a source video an import fetched.
	// ImportPreview (with ImportSourceAccount, ImportPreviewFolder,
	// ImportPreviewVideo and ImportPreviewCounts) is what
	// [Imports.Preview] says an import of a source library would bring in.
	ImportSourceFile    = v1.ImportSourceFile
	ImportPreview       = v1.ImportPreview
	ImportSourceAccount = v1.ImportSourceAccount
	ImportPreviewFolder = v1.ImportPreviewFolder
	ImportPreviewVideo  = v1.ImportPreviewVideo
	ImportPreviewCounts = v1.ImportPreviewCounts

	ImportPreviewParams                 = v1.PreviewImportRequest
	ImportPreviewResult                 = v1.PreviewImportResponse
	ImportUpdateSourceCredentialsParams = v1.UpdateImportSourceCredentialsRequest
	ImportUpdateSourceCredentialsResult = v1.UpdateImportSourceCredentialsResponse
	ImportExportMappingParams           = v1.ExportImportMappingRequest
	ImportExportMappingResult           = v1.ExportImportMappingResponse

	ImportSourceSkipReason = v1.ImportSourceSkipReason
	ImportMappingFormat    = v1.ImportMappingFormat
)

// ImportSourceType value for a Vimeo library. Not available yet: requests
// with it are refused with invalid_argument, code parameter_unsupported.
const ImportSourceTypeVimeo = v1.ImportSourceType_IMPORT_SOURCE_TYPE_VIMEO

// ImportPauseReason values for a source-library import whose credential the
// source rejected (SourceCredentialsInvalid) or that was deleted after 7 days
// (SourceCredentialsExpired). [Imports.UpdateSourceCredentials] resumes it.
const (
	ImportPauseReasonSourceCredentialsInvalid = v1.ImportPauseReason_IMPORT_PAUSE_REASON_SOURCE_CREDENTIALS_INVALID
	ImportPauseReasonSourceCredentialsExpired = v1.ImportPauseReason_IMPORT_PAUSE_REASON_SOURCE_CREDENTIALS_EXPIRED
)

// ImportSourceSkipReason values: why a video of a source library cannot be
// imported (ImportPreviewVideo.Reason).
const (
	ImportSourceSkipReasonUnspecified       = v1.ImportSourceSkipReason_IMPORT_SOURCE_SKIP_REASON_UNSPECIFIED
	ImportSourceSkipReasonNoDownloadAccess  = v1.ImportSourceSkipReason_IMPORT_SOURCE_SKIP_REASON_NO_DOWNLOAD_ACCESS
	ImportSourceSkipReasonNotOwner          = v1.ImportSourceSkipReason_IMPORT_SOURCE_SKIP_REASON_NOT_OWNER
	ImportSourceSkipReasonSourceUnavailable = v1.ImportSourceSkipReason_IMPORT_SOURCE_SKIP_REASON_SOURCE_UNAVAILABLE
)

// ImportMappingFormat values for [Imports.ExportMapping]. Unspecified means
// CSV.
const (
	ImportMappingFormatUnspecified = v1.ImportMappingFormat_IMPORT_MAPPING_FORMAT_UNSPECIFIED
	ImportMappingFormatCSV         = v1.ImportMappingFormat_IMPORT_MAPPING_FORMAT_CSV
	ImportMappingFormatJSON        = v1.ImportMappingFormat_IMPORT_MAPPING_FORMAT_JSON
)

// ---------- Billing setup, sign-up attribution ----------

type (
	// BillingCheckoutSession is a hosted checkout page that saves a payment
	// method and completes the organization's billing setup in one step.
	// [Billing.CreateBillingSession] returns it instead of a
	// BillingPortalSession while that setup has not been completed.
	BillingCheckoutSession = v1.BillingCheckoutSession

	// BillingPortalSessionResult is the whole CreateBillingPortalSession
	// answer: exactly one of Session and Checkout is set.
	BillingPortalSessionResult = v1.CreateBillingPortalSessionResponse

	// SignupAttribution is marketing attribution for a new organization
	// (OrgCreateParams.SignupAttribution). Optional; visible to Transcodely
	// staff only.
	SignupAttribution = v1.SignupAttribution
)
