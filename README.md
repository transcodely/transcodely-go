# Transcodely Go SDK

The official Go SDK for [Transcodely](https://www.transcodely.com) — encode video
into HLS, DASH and MP4 and write it to your own S3, GCS or R2 bucket, with DRM,
signed playback and deterministic output paths. Or let Transcodely host and
deliver it.

```bash
go get github.com/transcodely/transcodely-go
```

> Requires Go 1.23+.

## Quickstart

```go
package main

import (
    "context"
    "log"
    "os"

    "github.com/transcodely/transcodely-go"
    "google.golang.org/protobuf/proto"
)

func main() {
    client, err := transcodely.New(os.Getenv("TRANSCODELY_API_KEY"))
    if err != nil {
        log.Fatal(err)
    }

    job, err := client.Jobs.Create(context.Background(), &transcodely.JobCreateParams{
        InputUrl: "https://download.samplelib.com/mp4/sample-30s.mp4",
        // Write outputs to Transcodely-managed storage. Drop Managed and set
        // OutputOriginId to write to your own configured origin.
        Managed: proto.Bool(true),
        Outputs: []*transcodely.OutputSpec{{
            Type: transcodely.OutputFormatHLS,
            Video: []*transcodely.VideoVariant{
                {Codec: transcodely.VideoCodecH264, Resolution: transcodely.Resolution1080P},
                {Codec: transcodely.VideoCodecH264, Resolution: transcodely.Resolution720P},
            },
        }},
        // Optional: encode only a sub-range of the input. Applies job-wide and
        // reduces cost (billing keys off the produced output duration). Omit
        // EndSeconds (or leave 0) to encode through to the end of the input.
        Clip: &transcodely.ClipConfig{StartSeconds: 2, EndSeconds: 7},
    })
    if err != nil {
        log.Fatal(err)
    }
    log.Printf("created %s in status %s", job.GetId(), job.GetStatus())
}
```

## Design

The SDK mirrors Stripe's Go conventions:

- **Functional options** on `transcodely.New` — `WithBaseURL`, `WithHTTPClient`, `WithMaxRetries`, `WithUserAgent`, `WithAPIVersion`, `WithAutoIdempotency`.
- **Resource namespaces** off the root client: `client.Jobs`, `client.Videos`, `client.Uploads`, `client.Presets`, `client.Origins`, `client.IngestRules`, `client.Imports`, `client.PlaybackSigningKeys`, `client.Apps`, `client.APIKeys`, `client.Organizations`, `client.Memberships`, `client.Users`, `client.Health`, `client.WebhookEndpoints`, `client.Events`, `client.Billing`.
- **Typed errors** via `errors.As`. Concrete types implement the
  [`Error`](https://pkg.go.dev/github.com/transcodely/transcodely-go#Error) interface
  and expose `ErrorCode()` and `RequestID()`. Switch on `*NotFoundError`,
  `*RateLimitError`, `*InvalidRequestError`, etc.
- **Auto-pagination** via `*Iter[T]` — `Next()` / `Current()` / `Err()`.
- **Auto-idempotency** — every `Create`, `Videos.CreateFromUrl`, and
  `Imports.AddItems`, `Start`, `Pause` and `Resume` get a UUIDv4
  `Idempotency-Key`, reused on every retry of that call. Other calls, such as
  `Videos.CreateUpload`, are retried without one.
- **Streaming watches** via `*Stream[T]` — heartbeats are filtered, lost
  connections reconnect transparently, and a watch lasts as long as the job or
  video it follows. Bound it with `ctx` if you need a limit.
- **Wire format** is the same custom snake_case + lowercase-enum JSON the
  TypeScript and Python SDKs use, ported verbatim from the api repo's
  `internal/connect/codec.go`.

## Watch a job

```go
stream := client.Jobs.Watch(ctx, job.GetId())
defer stream.Close()
for stream.Next() {
    event := stream.Current()
    j := event.GetJob()
    log.Printf("[%s] progress=%d%%", j.GetStatus(), j.GetProgress())
    if j.GetStatus() == transcodely.JobStatusCompleted ||
        j.GetStatus() == transcodely.JobStatusFailed ||
        j.GetStatus() == transcodely.JobStatusCanceled {
        break
    }
}
if err := stream.Err(); err != nil {
    log.Fatal(err)
}
```

## Upload a file

`client.Uploads.PutFile` uploads a local file to hosting in one call and
returns the hosted video, already `processing`. A file that fits in one part
(25 MiB by default) goes up as a single PUT; anything larger uses a multipart
upload with four parts in flight, each retried with jittered backoff (network
errors, 5xx, 408 and 429; an expired part URL is re-signed and retried). If the
upload cannot finish, it is aborted server-side once every part in flight has
settled.

```go
video, err := client.Uploads.PutFile(ctx, "./talk.mp4", &transcodely.PutFileParams{
    // Any create field: Title, Tags, Visibility, Preset, AutoCaptions, ...
    Video: &transcodely.UploadCreateParams{Title: proto.String("Conference talk")},
    OnProgress: func(p transcodely.UploadProgress) {
        fmt.Printf("\r%d%%", p.Percent)
    },
})
if err != nil {
    log.Fatal(err)
}

ready, err := client.Videos.WaitUntilReady(ctx, video.GetId(),
    &transcodely.WaitOptions{Timeout: 30 * time.Minute})
var failed *transcodely.VideoFailedError
switch {
case errors.As(err, &failed):
    log.Fatalf("video ended %s: %v", failed.Status, err)
case err != nil:
    log.Fatal(err) // *WaitTimeoutError, ctx.Err(), or the read's own error
}
log.Println(ready.GetPlaybackUrl())
```

- `client.Uploads.Put(ctx, r, size, params)` uploads from any `io.Reader`;
  set `params.Video.Filename`. Reading more or fewer than `size` bytes fails
  the upload.
- Tune with `PartSize` (at least 5 MiB), `Concurrency` (default 4),
  `MaxRetries` (per part, default 4; a pointer, so `0` can disable retries),
  `RetryBaseDelay` (default 500 ms) and `PartTimeout` (default 5 min).
  Negative values are refused before anything is sent.
- Memory: each part in flight is held in memory, so a multipart upload uses
  about `Concurrency × PartSize` (100 MiB with the defaults); a single PUT
  reads the whole file (at most `PartSize`) into memory.
- Retries: each part gets `MaxRetries + 1` attempts, each bounded by
  `PartTimeout`, with a wait of `RetryBaseDelay × 2^k` (scaled by a random 0.5
  to 1, capped at 10 s) before retry `k`. With the defaults one part gives up
  after at most about 25 minutes. A `Retry-After` header from the storage
  endpoint is not honoured.
- Cancel `ctx` to stop: PUTs in flight and retry waits end at once, and the
  multipart upload is still aborted. The error is an `*UploadError` that
  unwraps to `context.Canceled`.
- A transfer failure is an `*UploadError` (`HTTPStatus()` is the storage
  endpoint's answer, when it gave one). API refusals keep their own types.
- Storage PUTs go through a plain HTTP client of the SDK's own, never the one
  passed to `WithHTTPClient`, so nothing that client adds to requests (an
  `Authorization` header, cookies) reaches the storage host. Set
  `PutFileParams.StorageHTTPClient` to use a proxy. Redirects from the
  storage endpoint are never followed, whichever client sends the PUT, and
  errors never include the presigned URL.
- `WaitUntilReady` polls every 2 s (`PollInterval`, at least 500 ms), and no
  single read runs past `Timeout`. It returns
  `*VideoFailedError` for `error` (the message carries the video's
  `error_message`), `archived` or `deleted`, and `*WaitTimeoutError` (which
  `errors.Is` `context.DeadlineExceeded`) when `Timeout` passes. `Timeout: 0`
  waits as long as `ctx` allows.

## Read the output report

Every completed output carries a report of what the file actually turned out to
be — measured from the encoded file, not copied from the request — plus the
verdict of comparing those measurements against what was asked for.

```go
job, err := client.Jobs.Get(ctx, jobID)
if err != nil {
    log.Fatal(err)
}
for _, out := range job.GetOutputs() {
    report := out.GetReport()
    if report == nil {
        continue // not measured — never "nothing wrong"
    }
    log.Printf("%s: %s %dx%d, %.1fs",
        out.GetId(),
        report.GetVideo().GetCodec(),
        report.GetVideo().GetWidth(),
        report.GetVideo().GetHeight(),
        report.GetDurationSeconds())

    if !report.GetVerdict().GetMatchesRequest() {
        for _, m := range report.GetVerdict().GetMismatches() {
            log.Printf("  %s: asked for %s, got %s",
                m.GetField(), m.GetExpected(), m.GetActual())
        }
    }
}
```

Branch on `m.GetField()` — it comes from a fixed vocabulary (`video.codec`,
`video.resolution`, `duration_seconds`, …) — rather than on the values beside it.

An output encoded with per-title content-aware analysis also carries
`report.GetContentAware()`: the VMAF target the search aimed at, the score it
reached on its samples, and the CRF it chose. It describes the SEARCH, not the
delivered file — `GetVmafAchieved()` scores short samples taken before the real
encode, which is never scored itself. It is nil on every ordinary output.

The same value carries the search curve. `GetSeedCrf()` is the CRF the rung
would have used without the search, so comparing it with `GetCrfChosen()` shows
what per-title actually changed. `GetMetTarget()` reports whether the target was
reached — when it is false, the chosen CRF is the best of a set that all fell
short. `GetProbes()` lists every point the search measured, in order:

```go
ca := report.GetContentAware()
if ca != nil {
    log.Printf("seed CRF %d → chose %d (met target: %t)",
        ca.GetSeedCrf(), ca.GetCrfChosen(), ca.GetMetTarget())
    for _, p := range ca.GetProbes() {
        log.Printf("  crf %d → vmaf %.2f, %.0f kbps",
            p.GetCrf(), p.GetVmaf(), p.GetBitrateKbps())
    }
}
```

A probe's `GetBitrateKbps()` is the sample's **video-only** rate — the search's
cuts drop audio, subtitles and data streams. Two probes compare directly against
each other, because each is the same cut of the source; comparing one against a
delivered file's bitrate, which includes every stream that file carries, compares
two different things. `GetProbes()` is empty on analyses that predate probe
reporting.

## Transcripts and insights

Every auto-generated caption track (subtitle operation `generate`) also writes
the transcript as `json`, `txt` and `md`. Ask for the opt-in insights pass
(summary, key points, chapters, questions, terms, highlights) on the same track:

```go
style := transcodely.TranscriptStyleClean // default; TranscriptStyleLiteral keeps fillers
track := &transcodely.SubtitleTrack{
    Operation:  transcodely.SubtitleOpGenerate,
    Transcript: &transcodely.TranscriptOptions{Style: &style},
    Insights:   &transcodely.InsightsOptions{Enabled: true},
}
```

For a hosted upload or URL ingest, set `AutoCaptions` and `AutoInsights` on
`UploadCreateParams`, `MultipartCreateParams` or `VideoCreateFromUrlParams`
instead (`AutoInsights` requires `AutoCaptions`; EUR 0.05 per video + EUR 0.005
per source minute on top of captions, at list price).

On a hosted video each rendition carries a short-lived `signed_url`, re-issued
on every read, so fetch the video right before downloading:

```go
video, err := client.Videos.Get(ctx, videoID)
if err != nil {
    log.Fatal(err)
}
for _, track := range video.GetTextTracks() {
    for _, r := range track.GetTranscriptRenditions() {
        if r.GetFormat() == transcodely.TranscriptFormatTXT {
            resp, err := http.Get(r.GetSignedUrl()) // plain-text transcript
            // ...
        }
    }
}
for _, ins := range video.GetInsights() {
    if ins.GetStatus() == transcodely.InsightsStatusReady {
        log.Println(ins.GetSummary())
        for _, ch := range ins.GetChapters() {
            log.Printf("%6.1fs  %s", ch.GetStartSeconds(), ch.GetTitle())
        }
    }
}
```

Jobs carry the same data: `job.GetSubtitleResults()[i].GetTranscriptRenditions()`
and `job.GetInsights()`. The `job.insights.ready` and `job.insights.failed`
webhook events (`transcodely.EventTypeJobInsightsReady` / `...Failed`) tell
you when an insights pass finishes.

A hosted video that already has AI captions can get insights without
transcribing again (EUR 0.05 per video + EUR 0.005 per source minute at list
price, charged only when ready):

```go
ins, err := client.Videos.GenerateInsights(ctx, &transcodely.VideoGenerateInsightsParams{
    Id: videoID, // Language is needed only when the video has several AI caption tracks
})
if err != nil {
    log.Fatal(err)
}
log.Println(ins.GetId(), ins.GetStatus()) // ins_..., pending
```

The entry also appears on `video.GetInsights()`. The `video.insights.ready` and
`video.insights.failed` webhook events (`transcodely.EventTypeVideoInsightsReady`
/ `...Failed`) carry the entry itself: read it with `event.Insights()`.

For your own watch page, `client.Videos.GetSeoMarkup` returns ready-to-paste
JSON-LD, a video-sitemap entry and an HTML fragment with the transcript:

```go
kit, err := client.Videos.GetSeoMarkup(ctx, &transcodely.VideoGetSeoMarkupParams{
    VideoId:  videoID,
    WatchUrl: "https://example.com/watch/42",
})
// kit.GetJsonLd(), kit.GetSitemapEntry(), kit.GetHtmlFragment()
```

## Highlight clips

A hosted video with ready insights can get short MP4 highlight clips cut
around the quotes insights picked (default up to 5 clips of 8 to 60 seconds,
padded 1.5 s each side). Each clip bills its rendered minutes at your encoding
rate, with no processing fee:

```go
maxCount := int32(3)
highlights, err := client.Videos.GenerateHighlights(ctx, &transcodely.VideoGenerateHighlightsParams{
    Id:     videoID, // Language is needed only when the video has insights in several languages
    Config: &transcodely.HighlightsConfig{MaxCount: &maxCount}, // optional; every field defaults
})
if err != nil {
    log.Fatal(err)
}
for _, h := range highlights {
    log.Println(h.GetId(), h.GetStartSeconds(), h.GetEndSeconds(), h.GetStatus()) // hl_..., pending
}
```

Or ask for them at upload time with `Highlights: &transcodely.HighlightsConfig{Enabled: true}`
next to `AutoInsights: true`. The clips appear on `video.GetHighlights()`; once
one is `transcodely.VideoHighlightStatusReady` it carries a `PlaybackUrl` and a
`PosterUrl`. The `video.highlights.ready` and `video.highlights.failed` webhook
events (`transcodely.EventTypeVideoHighlightsReady` / `...Failed`) fire once the
whole set has finished and carry the video: read it with `event.Video()`.

Each clip is rendered by an ordinary clip job, tagged with `transcodely_kind`,
`transcodely_highlight_id` and `transcodely_video_id` metadata. Metadata keys
starting with `transcodely_` are reserved for the platform: a job or ingest
rule that sets one is refused with `parameter_invalid` on `metadata.<key>`.

## Caption translation

A hosted video with AI captions can have them translated into other
languages without transcribing again. One captions-only job writes, per
target language, a caption track, its transcript renditions and (on HLS) a
caption rendition in the manifest; ready insights in the source language are
translated too unless `IncludeInsights` is `false`. Billed as the
`captions_translation` fee (EUR 0.02 per source minute per language, at least EUR 0.05 per language, delivered
languages only):

```go
res, err := client.Videos.TranslateCaptions(ctx, &transcodely.VideoTranslateCaptionsParams{
    Id:              videoID, // SourceLanguage is needed only when the video has several AI caption tracks
    TargetLanguages: []string{"ger", "spa"}, // ISO 639-2, up to 10
})
if err != nil {
    log.Fatal(err)
}
log.Println(res.GetJobId(), res.GetTargetLanguages(), res.GetEstimatedFeeEur())
for _, f := range res.GetInFlight() {
    log.Println("already translating:", f.GetLanguage(), f.GetJobId()) // not requested again
}
```

Or ask for it at upload time with `AutoTranslations: []string{"ger"}` next to
`AutoCaptions: true`, or on a captions job with `Translations` on the
`generate` subtitle track. Translated tracks carry `TranslatedFrom` (the source
language); translated insights entries do too. Deployments without the
feature refuse it with `parameter_unsupported`.

## Guide page

A public or unlisted hosted video with ready insights or a generated
transcript can have a shareable guide page (player, insights and full
transcript). `video.GetGuidePage()` is the video's own setting
(`transcodely.GuidePageSettingDefault` follows the app's
`HostingConfig.GuidePagesEnabled`; `...On` / `...Off` pin it), and
`video.GetGuidePageEnabled()` is the resulting effective value, with
`video.GetGuideUrl()` set only when the page would render:

```go
setting := transcodely.GuidePageSettingOn
video, err := client.Videos.Update(ctx, &transcodely.VideoUpdateParams{Id: videoID, GuidePage: &setting})
```

`guide_page_enabled` is absent from `video.*` webhook payloads, which do not
resolve the app default: read `GuidePage` there, or fetch the video for the
effective value and URL.

## Source retention

Original source files of hosted videos are temporary. Each one is deleted when
the app's retention window ends: 7 days after the video is ready by default, or
the app's `delete_source_after_days` (1 to 3650). Renditions and playback are
never affected. The video's `source_expires_at` says when its source will go,
and the `video.source_scheduled_for_deletion` webhook fires at least 72 hours
before.

To keep a source, retain it. A retained source is kept until you release it or
delete the video. It is billed as hosted storage at the standard storage rate
and appears on the invoice as "Retained source videos". Sources inside their
retention window are free.

```go
info, err := os.Stat("talk.mp4")
if err != nil {
    log.Fatal(err)
}

// At creation (also on VideoCreateFromUrlParams and the multipart create).
upload, err := client.Videos.CreateUpload(ctx, &transcodely.UploadCreateParams{
    Filename:     "talk.mp4",
    ContentType:  "video/mp4",
    SizeBytes:    info.Size(),
    SourcePinned: proto.Bool(true),
})
if err != nil {
    log.Fatal(err)
}

// Or later.
video, err := client.Videos.Update(ctx, &transcodely.VideoUpdateParams{
    Id:           upload.GetVideo().GetId(),
    SourcePinned: proto.Bool(true),
})
```

`UsageSummary` reports retained sources as their own pair,
`RetainedSourceGbAvg` and `RetainedSourceCost`. `StorageGbAvg` and
`StorageCost` cover the deliverables only.

While the source is still stored, `Videos.GetSourceDownloadUrl` returns a
one-hour link to the original file, exactly as uploaded. It is a bearer link:
do not log or share it. Once retention has deleted the source the call returns
`*PreconditionError`.

```go
dl, err := client.Videos.GetSourceDownloadUrl(ctx, videoID)
if err != nil {
    log.Fatal(err)
}
log.Printf("%s (until %s)", dl.GetDownloadUrl(), dl.GetExpiresAt().AsTime())
```

## Upload without processing

An upload is encoded for playback as soon as it completes. Set `Processing` to
`UploadProcessingNone` to store the file and encode nothing: the video settles
in status `"uploaded"` (`VideoStatusUploaded`), is not playable, and serves as
the input of jobs you create yourself (`JobCreateParams.InputVideoId`). The
options that shape the automatic encode (`Preset`, `AutoCaptions`,
`Highlights`, ...) are refused alongside it, and `ContentType` must be a
`video/*` or `audio/*` type (or `application/octet-stream`).

The stored source follows the app's source retention, capped at the platform's
default (currently 7 days): it is deleted after that unless you pin it
(`SourcePinned`), and a pinned source is billed as a retained source.

```go
video, err := client.Uploads.PutFile(ctx, "talk.mov", &transcodely.PutFileParams{
    Video: &transcodely.UploadCreateParams{Processing: transcodely.UploadProcessingNone},
})
// video.GetStatus() == "uploaded"
```

`Videos.WaitUntilReady` returns a `*VideoFailedError` for an `"uploaded"`
video, since it never becomes ready.

## Download an output file

`Jobs.GetOutputDownloadUrl` returns a link, valid for one hour by default, that
downloads one completed single-file output (mp4, webm, mov, mkv) of a job
writing to Transcodely storage. It is a bearer link: do not log or share it. A refusal is a
`*PreconditionError` whose `ErrorCode()` is `output_not_completed`,
`output_not_single_file` (HLS, DASH and adaptive outputs are many files),
`output_not_managed` (the job writes to your own storage) or `output_deleted`.

```go
dl, err := client.Jobs.GetOutputDownloadUrl(ctx, job.GetId(), job.GetOutputs()[0].GetId())
if err != nil {
    log.Fatal(err)
}
log.Printf("%s (%s, until %s)", dl.GetDownloadUrl(), dl.GetFilename(), dl.GetExpiresAt().AsTime())
```

## Video expiry

`ExpiresAt` deletes the whole video at, or within about an hour after, that time
(source, renditions and every
file jobs wrote for it in Transcodely storage), exactly as `Videos.Delete`
would, including the `video.deleted` webhook. Outputs written to your own
storage are never touched. It must be between one hour and 3650 days ahead. Set
it on `UploadCreateParams`, `MultipartCreateParams` or
`VideoCreateFromUrlParams`, and change or clear it with `Videos.Update`:

```go
info, err := os.Stat("talk.mp4")
if err != nil {
    log.Fatal(err)
}

// Keep the video for 30 days.
upload, err := client.Videos.CreateUpload(ctx, &transcodely.UploadCreateParams{
    Filename:    "talk.mp4",
    ContentType: "video/mp4",
    SizeBytes:   info.Size(),
    ExpiresAt:   timestamppb.New(time.Now().Add(30 * 24 * time.Hour)),
})
if err != nil {
    log.Fatal(err)
}

// Keep it after all.
video, err := client.Videos.Update(ctx, &transcodely.VideoUpdateParams{
    Id:             upload.GetVideo().GetId(),
    ClearExpiresAt: proto.Bool(true),
})
```

## Search and sort videos

`Videos.List` filters by a text `Query` (title, description or tag, ignoring
case), `Tags` (videos carrying every one) and `Visibility`, and sorts by
`OrderBy`. The iterator sends the same filters with every page.

```go
iter := client.Videos.List(ctx, &transcodely.VideoListParams{
    Query:      proto.String("intro"),
    Tags:       []string{"course"},
    Visibility: proto.String("public"),
    OrderBy:    transcodely.VideoListOrderDurationDesc,
})
for iter.Next() {
    log.Println(iter.Current().GetTitle())
}
```

To list the jobs that used a hosted video as input (captions, translations,
insights, highlight clips, re-encodes), set `JobListParams.InputVideoId`.

## Playback analytics

`Videos.GetStats` reads one video and `Videos.ListTopVideos` ranks an app's
videos. `Videos.GetPlaybackSeries` returns the app's daily totals over a window
of up to 90 days (the last 30 by default), one row per day including days
without playback:

```go
series, err := client.Videos.GetPlaybackSeries(ctx, &transcodely.VideoGetPlaybackSeriesParams{
    StartDate: proto.String("2026-11-01"),
    EndDate:   proto.String("2026-11-30"),
})
if err != nil {
    log.Fatal(err)
}
for _, day := range series.GetDaily() {
    log.Printf("%s %d plays", day.GetDate(), day.GetPlays())
}
```

## Iterate every job

```go
iter := client.Jobs.List(ctx, &transcodely.JobListParams{
    Pagination: &transcodely.PaginationRequest{Limit: 50},
})
for iter.Next() {
    job := iter.Current()
    log.Printf("%s %s", job.GetId(), job.GetStatus())
}
if err := iter.Err(); err != nil {
    log.Fatal(err)
}
```

To resume a listing, set `Pagination.Cursor` to a `next_cursor` saved from an
earlier page; the iterator starts there and then follows the server's cursor
until it is empty.

## Typed error handling

```go
job, err := client.Jobs.Get(ctx, "job_does_not_exist")
if err != nil {
    var notFound *transcodely.NotFoundError
    var invalid  *transcodely.InvalidRequestError
    var rate     *transcodely.RateLimitError
    switch {
    case errors.As(err, &notFound):
        log.Printf("not found, request id: %s", notFound.RequestID())
    case errors.As(err, &invalid):
        for _, v := range invalid.Errors() {
            log.Printf("%s: %s", v.Field, v.Description)
        }
    case errors.As(err, &rate):
        time.Sleep(rate.RetryAfter)
    default:
        log.Fatal(err)
    }
}
```

Every validation refusal, whether the request schema, a codec check or a feature
rule caught it, comes back as an `*InvalidRequestError` listing every bad field
at once. Each violation's `Description` starts with that field's error code in
brackets, for example `[parameter_out_of_range] value must be ...`, and
`ErrorCode()` holds the error type, such as `validation_error`,
`invalid_request_error`, `codec_error` or `feature_error`. A refusal that names
no field carries no detail, so its code is empty. `Type()` holds the Connect
code, `invalid_argument`.

## Origins

An **origin** is a storage location Transcodely reads source media from, writes
outputs to, or both. Create one with `client.Origins.Create` — the provider is
inferred from which config block you set, so there is no `provider` field to
pass. `Permissions` is required: `OriginPermissionRead`,
`OriginPermissionWrite` or both. An origin used as `OutputOriginId` needs
write; HTTP origins are read-only.

### Amazon S3

```go
origin, err := client.Origins.Create(ctx, &transcodely.OriginCreateParams{
    Name:        "Marketing assets",
    Permissions: []transcodely.OriginPermission{transcodely.OriginPermissionRead},
    S3: &transcodely.S3OriginConfig{
        Bucket: "my-bucket",
        Region: "us-east-1",
        Credentials: &transcodely.S3Credentials{
            AccessKeyId:     os.Getenv("AWS_ACCESS_KEY_ID"),
            SecretAccessKey: os.Getenv("AWS_SECRET_ACCESS_KEY"),
        },
    },
})
```

### Google Cloud Storage

```go
origin, err := client.Origins.Create(ctx, &transcodely.OriginCreateParams{
    Name:        "GCS source",
    Permissions: []transcodely.OriginPermission{transcodely.OriginPermissionRead},
    Gcs: &transcodely.GcsOriginConfig{
        Bucket: "my-gcs-bucket",
        Credentials: &transcodely.GcsCredentials{
            ServiceAccountJson: os.Getenv("GCP_SERVICE_ACCOUNT_JSON"),
        },
    },
})
```

### Public HTTP

```go
origin, err := client.Origins.Create(ctx, &transcodely.OriginCreateParams{
    Name:        "CDN mirror",
    Permissions: []transcodely.OriginPermission{transcodely.OriginPermissionRead},
    Http: &transcodely.HttpOriginConfig{
        BaseUrl: "https://media.example.com",
    },
})
```

### Cloudflare R2

R2 issues S3-compatible access keys, so it reuses `S3Credentials`. Point at the
bucket either by **account ID** (Transcodely derives the endpoint, with an
optional data-residency `Jurisdiction`) or by an explicit **endpoint** URL:

```go
origin, err := client.Origins.Create(ctx, &transcodely.OriginCreateParams{
    Name:        "R2 source",
    Permissions: []transcodely.OriginPermission{transcodely.OriginPermissionRead},
    R2: &transcodely.R2OriginConfig{
        Bucket:       "my-r2-bucket",
        AccountId:    os.Getenv("R2_ACCOUNT_ID"),    // 32 lowercase hex chars
        Jurisdiction: transcodely.R2JurisdictionEU,  // optional: Default, EU, FedRAMP
        Credentials: &transcodely.S3Credentials{
            AccessKeyId:     os.Getenv("R2_ACCESS_KEY_ID"),
            SecretAccessKey: os.Getenv("R2_SECRET_ACCESS_KEY"),
        },
    },

    // Endpoint escape hatch — set this *instead of* AccountId/Jurisdiction:
    //
    // endpoint := "https://<account>.r2.cloudflarestorage.com"
    // R2: &transcodely.R2OriginConfig{
    //     Bucket:      "my-r2-bucket",
    //     Endpoint:    &endpoint,
    //     Credentials: &transcodely.S3Credentials{ /* ... */ },
    // },
})
```

> Provide **exactly one** of `AccountId` or `Endpoint`, and only set
> `Jurisdiction` alongside `AccountId`. Both rules are enforced server-side and
> surface as an `*transcodely.InvalidRequestError`.

## Ingest rules

An ingest rule is a standing instruction on one readable origin: *when an object
matching these filters lands, create this job for it*. Your storage provider
posts its object-created events to the rule's endpoint, and no server of yours
is in the path. Amazon S3 via SNS, Google Cloud Storage via a Pub/Sub push
subscription, Supabase Storage via a database webhook, and a generic shape for
anything else are all recognised from the payload.

```go
created, err := client.IngestRules.Create(ctx, &transcodely.IngestRuleCreateParams{
    OriginId: "ori_a1b2c3d4e5f6",
    Name:     "Watch uploads/",
    Filters: &transcodely.IngestRuleFilters{
        Prefix:   "uploads/",
        Suffixes: []string{".mp4", ".mov"},
        MinBytes: 1024, // ignore the zero-byte placeholder some clients write first
    },
    Action: &transcodely.IngestRuleAction{
        Outputs:  []*transcodely.OutputSpec{{Preset: proto.String("h264_film_1080p_standard")}},
        Managed:  true, // host and deliver the result; set OutputOriginId for your own bucket
        Priority: transcodely.JobPriorityStandard,
    },
})
if err != nil {
    log.Fatal(err)
}

log.Printf("point your bucket notifications at %s", created.Rule.GetEndpointUrl())
log.Printf("secret (shown once): %s", created.Secret)
```

`created.Secret` is the **only** time the inbound secret is readable — store it
wherever the event sender will read it from. A later `Get` returns just
`GetSecretPrefix()` and `GetSecretHint()`. Lost it? `Update` with
`RotateSecret: true` issues a new one, and the previous one keeps working for
24 hours so the sender can be changed without dropping an event.

Every delivery is recorded, whether or not it became a job:

```go
events := client.IngestRules.ListEvents(ctx, &transcodely.IngestEventListParams{
    RuleId: proto.String(created.Rule.GetId()),
})
for events.Next() {
    e := events.Current()
    log.Printf("%s %s %s -> %s %s", e.GetId(), e.GetSource(), e.GetObjectKey(), e.GetStatus(), e.GetReason())
}
if err := events.Err(); err != nil {
    log.Fatal(err)
}
```

A `skipped` event names why in `GetReason()` — `filter_prefix`, `filter_suffix`,
`filter_content_type`, `filter_size`, `bucket_mismatch`, `rule_disabled`,
`duplicate`, or `reserved_object` (the file Transcodely writes to validate an
origin). A `failed` one carries the API error code that refused the job, such as
`limit_exceeded`.

Deduplication is permanent: an object is identified by (rule, bucket, key,
etag), so re-sending the event or re-uploading the same bytes produces nothing.
To give an object another pass — one that arrived while the rule was paused, or
was refused while the account was over its cap — replay it:

```go
replayed, err := client.IngestRules.ReplayEvent(ctx, "sev_a1b2c3d4e5f6g7")
if err != nil {
    log.Fatal(err)
}
log.Printf("%s is back in %s", replayed.GetId(), replayed.GetStatus())
```

Only `skipped` and `failed` events can be replayed. When an `Update` switches a
paused rule back on, the response tells you how large that backlog is in
`EventsSkippedWhileDisabled`.

Before wiring the provider up, dry-run a key against the rule with
`client.IngestRules.Test(...)`: it reports whether the filters match and, when
they do, the exact job request the rule would submit. Nothing is stored.

## Your prices

`Apps.GetPricing` lists every chargeable item with the EUR rate your app pays,
whether your account has a custom rate for it, and the public list price.
Pass `""` to price the API key's own app.

```go
pricing, err := client.Apps.GetPricing(ctx, "")
if err != nil {
	log.Fatal(err)
}
for _, e := range pricing.Entries {
	if e.BasePrice != nil {
		fmt.Printf("%s / %s: %.6f %s (%s) custom=%v\n", e.GroupLabel, e.Label, e.GetBasePrice(), pricing.Currency, e.Unit, e.Custom)
	}
	if e.Multiplier != nil {
		fmt.Printf("%s / %s: x%.4f custom=%v\n", e.GroupLabel, e.Label, e.GetMultiplier(), e.Custom)
	}
}
```

Prices are fixed when a job is created, so a price change applies to jobs
created after it.

## Protected playback

A playback token lets one viewer watch one video in the hosted player,
including a private video. It is a compact JWT signed with HS256, prefixed
`ptk_`. Put it on the player URL:
`https://play.transcodely.com/v/{video_id}?token=ptk_…`.

### Playback signing keys

A key signs tokens. Its secret (`pss_…`) is shown **once**, in the result of
`Create` or `Rotate`. Store it securely right away; it cannot be retrieved
again. Never log those results: printing them prints the secret. An app has at
most 5 keys that have not expired.

```go
created, err := client.PlaybackSigningKeys.Create(ctx, &transcodely.PlaybackSigningKeyCreateParams{
    Name: proto.String("WordPress site"),
})
if err != nil {
    log.Fatal(err)
}
keyID, secret := created.GetKey().GetId(), created.GetSecret() // store both now

// Rotate: a NEW key id and secret; the old key keeps verifying for
// ExpirePreviousIn seconds (default 86400). 0 revokes every token it signed.
rotated, err := client.PlaybackSigningKeys.Rotate(ctx, &transcodely.PlaybackSigningKeyRotateParams{
    Id:               keyID,
    ExpirePreviousIn: proto.Int32(3600),
})
if err != nil {
    log.Fatal(err)
}
keyID, secret = rotated.GetKey().GetId(), rotated.GetSecret()

keys := client.PlaybackSigningKeys.List(ctx, nil) // newest first, secrets never returned
for keys.Next() {
    k := keys.Current()
    log.Printf("%s %s …%s", k.GetId(), k.GetStatus(), k.GetSecretHint())
}
if err := keys.Err(); err != nil {
    log.Fatal(err)
}

// Delete expires a key now; every token it signed stops opening the player.
if _, err := client.PlaybackSigningKeys.Delete(ctx, keyID); err != nil {
    log.Fatal(err)
}
```

`Create` carries an automatic `Idempotency-Key`, so a retry after a lost
response never mints a second key (the API answers it with a
`*ConflictError`). A key can be rotated once, so a retried `Rotate` never
rotates twice: it gets `playback_signing_key_already_rotated`. In both cases
the first attempt's secret was lost with its response: delete that key, or
rotate the key whose `RotatedFrom` is the old id.

### Sign a token on your server

`SignPlaybackToken` makes no network call. Use the key's whole secret,
`pss_` prefix included.

```go
token, err := transcodely.SignPlaybackToken(transcodely.PlaybackTokenParams{
    KeyID:         keyID,
    Secret:        secret,
    VideoID:       "vid_a1b2c3d4e5f6g7",
    ViewerID:      "user_8841",       // optional: your own opaque id, enables viewer progress
    ExpiresIn:     4 * 60 * 60,       // seconds, 60 to 86400; 0 means 14400
    OverlayText:   "ana@example.com", // optional: drawn over the video
    MaxResolution: "1080p",           // optional: 480p, 720p, 1080p, 1440p or 2160p
})
if err != nil {
    log.Fatal(err) // names the field; never contains the secret
}
src := "https://play.transcodely.com/v/vid_a1b2c3d4e5f6g7?token=" + url.QueryEscape(token)
```

Values are checked as the API checks them, and an out-of-range value is an
error, not clamped. The viewer id is 1 to 128 characters (Unicode code
points), at most 512 bytes once JSON-encoded, with no control characters. The
claims are signed, not encrypted: anyone who sees the URL can read the viewer
id and the overlay, so keep the viewer id opaque. The token is a credential:
do not log it.

### Mint a token with the API

```go
minted, err := client.Videos.CreatePlaybackToken(ctx, &transcodely.VideoCreatePlaybackTokenParams{
    VideoId:     "vid_a1b2c3d4e5f6g7",
    ViewerId:    proto.String("user_8841"),
    ExpiresIn:   proto.Int32(14400),
    OverlayText: proto.String("ana@example.com"),
})
if err != nil {
    log.Fatal(err)
}
iframeSrc := minted.GetPlayerUrl() // the player page with the token, ready to embed
```

The API signs with the app's newest active key, and creates one if the app has
none. Tokens are not stored and cannot be revoked one by one: rotate the key
with `ExpirePreviousIn: proto.Int32(0)`.

### Allowed embed domains

By default the player can be embedded on any site. List the sites allowed to
frame it (up to 20; `*.example.com` does not include `example.com`, so list
both):

```go
app, err := client.Apps.UpdateHostingConfig(ctx, &transcodely.AppUpdateHostingConfigParams{
    Id: "app_k1l2m3n4o5",
    HostingConfig: &transcodely.HostingConfig{
        AllowedEmbedDomains: []string{"example.com", "*.example.com"},
    },
})

// An empty list leaves the setting unchanged. To allow every site again:
app, err = client.Apps.UpdateHostingConfig(ctx, &transcodely.AppUpdateHostingConfigParams{
    Id:                       "app_k1l2m3n4o5",
    ClearAllowedEmbedDomains: true,
})
```

## Viewer progress

Progress is recorded for player pages opened with a token that carries a
viewer id. Each record says how much of the video was played
(`PlayedSeconds`, `PercentPlayed`), where to resume (`PositionSeconds`) and
whether the viewer completed it (`Completed`, at `CompleteThreshold`, default
0.9). Progress counts what was played; it does not measure attention.

```go
p, err := client.Videos.GetViewerProgress(ctx, &transcodely.VideoGetViewerProgressParams{
    VideoId:  "vid_a1b2c3d4e5f6g7",
    ViewerId: "user_8841",
})
var notFound *transcodely.NotFoundError
switch {
case errors.As(err, &notFound): // viewer_progress_not_found: not started
case err != nil:
    log.Fatal(err)
default:
    log.Printf("played %.0f%%, completed %v", 100*p.GetPercentPlayed(), p.GetCompleted())
}

// One viewer's records (or set VideoId, or Tag, instead), newest first.
records := client.Videos.ListViewerProgress(ctx, &transcodely.VideoListViewerProgressParams{
    ViewerId: "user_8841",
})
for records.Next() {
    r := records.Current()
    log.Printf("%s: %.0f s played", r.GetVideoId(), r.GetPlayedSeconds())
}
if err := records.Err(); err != nil {
    log.Fatal(err)
}

// A course roll-up: the videos carrying a tag.
summary, err := client.Videos.SummarizeViewerProgress(ctx, &transcodely.VideoSummarizeViewerProgressParams{
    Tag: proto.String("course:intro"),
})
if err != nil {
    log.Fatal(err)
}
log.Printf("%d viewers completed every video", summary.GetViewersCompletedAll())

// A CSV export, built in the background. At most 5 per app per hour.
export, err := client.Videos.CreateProgressExport(ctx, &transcodely.VideoCreateProgressExportParams{
    Tag: proto.String("course:intro"),
})
if err != nil {
    log.Fatal(err)
}
for export.GetStatus() == transcodely.ProgressExportStatusPending {
    time.Sleep(5 * time.Second)
    if export, err = client.Videos.GetProgressExport(ctx, export.GetId()); err != nil {
        log.Fatal(err)
    }
}
downloadURL := export.GetDownloadUrl() // valid for one hour; treat it like a password

// Erasure request: every record of the viewer in the app.
deleted, err := client.Videos.DeleteViewerData(ctx, &transcodely.VideoDeleteViewerDataParams{
    ViewerId: "user_8841",
})
if err != nil {
    log.Fatal(err)
}
log.Printf("deleted %d records", deleted.GetDeletedCount())
```

The `video.viewer.completed` webhook fires once per record when it first
becomes completed. Its payload is the progress record:

```go
if event.Type == transcodely.EventTypeVideoViewerCompleted {
    if p, ok := event.ViewerProgress(); ok {
        log.Printf("%s completed %s", p.GetViewerId(), p.GetVideoId())
    }
}
```

## Free-tier limits and truncated videos

While an organization has no usable payment method, its apps get the free
tier's limits. `Apps.GetEffectiveLimits` says what a new job or video may ask
for right now. A hosted video longer than the free tier's output limit is
processed up to that length and carries `Video.Truncation`:

```go
limits, err := client.Apps.GetEffectiveLimits(ctx, "app_k1l2m3n4o5")
if err != nil {
    log.Fatal(err)
}
if limits.GetFreeTier() {
    log.Printf("free tier: outputs up to %d s", limits.GetMaxOutputDurationSeconds())
}

video, err := client.Videos.Get(ctx, "vid_a1b2c3d4e5f6g7")
if err != nil {
    log.Fatal(err)
}
if t := video.GetTruncation(); t != nil {
    log.Printf("only the first %.0f s of %.0f s were processed (%s)",
        t.GetEncodedDurationSeconds(), t.GetSourceDurationSeconds(), t.GetReason())
}
```

A truncated video stays shortened. To get all of it, add a payment method and
upload the file again.

## Billing setup

`Billing.CreateBillingSession` (dashboard session token plus `WithOrganization`)
returns either a portal `Session` or, while the organization's billing setup is
incomplete, a hosted `Checkout`. Send the browser to whichever is set.
`CreateBillingPortalSession` is deprecated: it returns nil when the answer is a
checkout.

```go
res, err := client.Billing.CreateBillingSession(ctx)
if err != nil {
    log.Fatal(err)
}
redirect := res.GetSession().GetUrl()
if c := res.GetCheckout(); c != nil {
    redirect = c.GetUrl()
}
```

`BillingProfile.CheckoutAvailable` says whether a checkout can be started at
all on this deployment. When it is false, an organization without a
subscription gets `billing_setup_unavailable` instead of a checkout, so show
that payment setup is not open yet rather than a button that fails.

## Vimeo import: not available yet

The protos and `Imports.Preview`, `Imports.UpdateSourceCredentials` and
`Imports.ExportMapping` describe importing a Vimeo library, but Vimeo import
is **not available yet**. Every request with a `vimeo` source is refused with
`*InvalidRequestError` before anything is stored or Vimeo is called:
`ErrorCode()` is `validation_error`, and `Errors()[0].Description` is
`[parameter_unsupported] Vimeo import is not available yet.` A Vimeo access
token is a secret: never log the params that carry it.

## Configuration

| Option | Default | Notes |
|---|---|---|
| `WithBaseURL(url)` | `https://api.transcodely.com` | Override for staging or self-hosted |
| `WithHTTPClient(c)` | `&http.Client{Timeout: 60s}` | Inject a custom transport. The timeout covers each ordinary call; on a watch it covers silence, not the total duration |
| `WithMaxRetries(n)` | `2` | Network errors, timeouts, 503 and rate-limit 429s are retried with jitter. HTTP 500 and quota 429s such as `limit_exceeded` are returned at once |
| `WithUserAgent(ua)` | — | Appended to the default `transcodely-go/<version>` |
| `WithAPIVersion(v)` | calendar version baked at SDK build time | Sent as `Transcodely-Version` header |
| `WithAutoIdempotency(b)` | `true` | Auto-generate a UUIDv4 `Idempotency-Key` on `Create` calls, `Videos.CreateFromUrl` and import state changes |

## Environment variables

The SDK does not read any environment variables itself. Pass `os.Getenv(...)`
into `New(...)` so your callers stay in control.

## Examples

See [`examples/`](examples/) for ready-to-run programs:

- `01_create_job` — submit a job
- `02_watch_job` — stream a job to completion
- `03_pagination` — iterate every job
- `04_error_handling` — typed error matching
- `08_transcript_insights` — download a hosted video's transcript and print its insights
- `09_protected_playback` — sign or mint a playback token for one viewer and read their progress
- `10_upload_file` — upload a local file with progress and wait until it is ready

## Generated code

`internal/gen/` holds the protobuf-generated message and Connect-RPC client
types. Treat it as opaque — the public API surface is everything in the root
package; lift types you need via the re-exports in [`types.go`](types.go).

## License

MIT — see [LICENSE](LICENSE).
