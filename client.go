// Package transcodely is the official Go SDK for Transcodely — encode video into
// HLS, DASH and MP4 and write it to your own S3, GCS or R2 bucket, with DRM,
// signed playback and deterministic output paths. Or let Transcodely host and
// deliver it.
//
// Get an API key at https://www.transcodely.com and start transcoding:
//
//	import (
//	    "context"
//	    "log"
//	    "os"
//
//	    "github.com/transcodely/transcodely-go"
//	    "google.golang.org/protobuf/proto"
//	)
//
//	func main() {
//	    client, err := transcodely.New(os.Getenv("TRANSCODELY_API_KEY"))
//	    if err != nil {
//	        log.Fatal(err)
//	    }
//	    job, err := client.Jobs.Create(context.Background(), &transcodely.JobCreateParams{
//	        InputUrl: "https://example.com/in.mp4",
//	        // Write outputs to Transcodely-managed storage. Drop Managed and set
//	        // OutputOriginId to write to your own bucket instead.
//	        Managed: proto.Bool(true),
//	        Outputs: []*transcodely.OutputSpec{
//	            {Type: transcodely.OutputFormatHLS, Video: []*transcodely.VideoVariant{
//	                {Codec: transcodely.VideoCodecH264, Resolution: transcodely.Resolution1080P},
//	            }},
//	        },
//	    })
//	    if err != nil {
//	        log.Fatal(err)
//	    }
//	    log.Printf("created %s in %s", job.GetId(), job.GetStatus())
//	}
//
// All resources hang off the root [Client]: Jobs, Videos, Uploads, Presets,
// Origins, IngestRules, Imports, PlaybackSigningKeys, Apps, APIKeys,
// Organizations, Memberships, Users, Health, WebhookEndpoints, Events, Billing.
//
// Verify inbound webhook deliveries with the package-level [ConstructEvent].
// Sign playback tokens on your own server with the package-level
// [SignPlaybackToken] (no network call).
//
// Errors are typed; switch on them with errors.As. See the [Error] interface
// for the common surface and [APIConnectionError], [APIError],
// [AuthenticationError], [PermissionError], [NotFoundError], [ConflictError],
// [RateLimitError], [InvalidRequestError], [PreconditionError] for the
// concrete classes.
package transcodely

import (
	"errors"

	"connectrpc.com/connect"

	"github.com/transcodely/transcodely-go/internal/codec"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// ErrMissingAPIKey is returned by New when no API key is supplied.
var ErrMissingAPIKey = errors.New("transcodely: api key is required")

// Client is the root Transcodely API client. Construct one with [New], then
// reach the resource you need via the typed namespace fields.
//
// A *Client is safe for concurrent use by multiple goroutines and is meant to
// live for the lifetime of your process. The underlying *http.Client is
// shared across every RPC and connection-pools transparently.
type Client struct {
	cfg *config

	Jobs    *Jobs
	Videos  *Videos
	Presets *Presets
	Origins *Origins

	// Uploads pushes a local file or a reader to hosting in one call:
	// single or multipart PUT, retries, progress and abort included. See
	// [Uploads].
	Uploads *Uploads

	// IngestRules turns objects landing in a watched bucket into jobs, with
	// no server of yours in the path. See [IngestRules].
	IngestRules *IngestRules

	// Imports brings a whole video library in as hosted videos: a list of
	// source URLs, a quote, and a spend cap. See [Imports].
	Imports *Imports

	// PlaybackSigningKeys manages the secrets that sign playback tokens for
	// the hosted player. See [PlaybackSigningKeys] and [SignPlaybackToken].
	PlaybackSigningKeys *PlaybackSigningKeys

	Apps          *Apps
	APIKeys       *APIKeys
	Organizations *Organizations
	Memberships   *Memberships
	Users         *Users
	Health        *Health

	WebhookEndpoints *WebhookEndpoints
	Events           *Events

	// Billing reads the organization's invoices, billing profile, budget and
	// outstanding balance. Requires a dashboard session token for an org owner
	// plus [WithOrganization]; API keys are rejected.
	Billing *Billing
}

// New constructs a Client. apiKey is required and should be a value like
// `ak_…`. Pass any number of [Option]s to override
// defaults.
func New(apiKey string, opts ...Option) (*Client, error) {
	if apiKey == "" {
		return nil, ErrMissingAPIKey
	}
	cfg := defaultConfig()
	cfg.apiKey = apiKey
	for _, o := range opts {
		o(cfg)
	}

	jsonCodec := codec.NewProtoJSONCodec()
	unaryOpts := []connect.ClientOption{
		connect.WithProtoJSON(),
		connect.WithCodec(jsonCodec),
		connect.WithInterceptors(
			authInterceptor(cfg),
			idempotencyInterceptor(cfg),
			retryInterceptor(cfg),
		),
	}
	streamOpts := []connect.ClientOption{
		connect.WithProtoJSON(),
		connect.WithCodec(jsonCodec),
		connect.WithInterceptors(streamingAuthInterceptor(cfg)),
	}

	watchClient := watchHTTPClient{cfg: cfg}

	c := &Client{cfg: cfg}

	c.Jobs = newJobs(transcodelyv1connect.NewJobServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...),
		transcodelyv1connect.NewJobServiceClient(watchClient, cfg.baseURL, streamOpts...),
		cfg)
	c.Videos = newVideos(transcodelyv1connect.NewVideoServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...),
		transcodelyv1connect.NewVideoServiceClient(watchClient, cfg.baseURL, streamOpts...),
		cfg)
	c.Uploads = newUploads(c.Videos)
	c.Presets = newPresets(transcodelyv1connect.NewPresetServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))
	c.Origins = newOrigins(transcodelyv1connect.NewOriginServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))
	c.IngestRules = newIngestRules(transcodelyv1connect.NewIngestRuleServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))
	c.Imports = newImports(transcodelyv1connect.NewImportServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))
	c.PlaybackSigningKeys = newPlaybackSigningKeys(transcodelyv1connect.NewPlaybackSigningKeyServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))
	c.Apps = newApps(transcodelyv1connect.NewAppServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))
	c.APIKeys = newAPIKeys(transcodelyv1connect.NewAPIKeyServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))
	c.Organizations = newOrganizations(transcodelyv1connect.NewOrganizationServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))
	c.Memberships = newMemberships(transcodelyv1connect.NewMembershipServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))
	c.Users = newUsers(transcodelyv1connect.NewUserServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))
	c.Health = newHealth(transcodelyv1connect.NewHealthServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))

	c.Billing = newBilling(transcodelyv1connect.NewBillingServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...))

	webhookClient := transcodelyv1connect.NewWebhookServiceClient(cfg.httpClient, cfg.baseURL, unaryOpts...)
	c.WebhookEndpoints = newWebhookEndpoints(webhookClient)
	c.Events = newEvents(webhookClient)

	return c, nil
}
