package transcodely

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	v1 "github.com/transcodely/transcodely-go/internal/gen/transcodely/v1"
	"github.com/transcodely/transcodely-go/internal/gen/transcodely/v1/transcodelyv1connect"
)

// PlaybackSigningKeys is the Stripe-style namespace for an app's playback
// signing keys: the secrets that sign playback tokens. Reach it via
// client.PlaybackSigningKeys.
//
// A playback token lets one viewer watch one video in the hosted player,
// including a private video. Sign tokens on your own server with
// [SignPlaybackToken] (no network call) using a key's id and secret, or mint
// them with [Videos.CreatePlaybackToken].
//
// A key's secret ("pss_" + 43 characters) is shown once: in the result of
// [PlaybackSigningKeys.Create] and [PlaybackSigningKeys.Rotate]. It cannot be
// retrieved again; store it securely the moment you receive it, and never log
// or print those results. Keys are app-scoped; an app has at most 5 keys that
// have not expired.
type PlaybackSigningKeys struct {
	client transcodelyv1connect.PlaybackSigningKeyServiceClient
}

func newPlaybackSigningKeys(c transcodelyv1connect.PlaybackSigningKeyServiceClient) *PlaybackSigningKeys {
	return &PlaybackSigningKeys{client: c}
}

// Create makes a playback signing key for an app (params.AppId; optional
// with an API key, which uses its own app) and returns it with its secret
// (Key and Secret on the result). The secret is shown only here: store it
// securely now, it cannot be retrieved again.
//
// A sixth key that has not expired is refused with failed_precondition, code
// playback_signing_key_limit_reached.
//
// Create carries an automatic Idempotency-Key, so with an API key a retry
// after a lost response never mints a second key: the API answers it with a
// *ConflictError instead. The key the first attempt created exists, but its
// secret was lost with the response; Delete it (it is the newest in List) and
// create another.
func (p *PlaybackSigningKeys) Create(ctx context.Context, params *PlaybackSigningKeyCreateParams) (*PlaybackSigningKeyCreateResult, error) {
	if params == nil {
		params = &PlaybackSigningKeyCreateParams{}
	}
	resp, err := p.client.Create(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// List returns an iterator over an app's playback signing keys (params.AppId;
// optional with an API key), newest first, expired ones included. Secrets are
// never returned; SecretHint shows the last four characters. The API returns
// at most 100 keys in one page.
func (p *PlaybackSigningKeys) List(ctx context.Context, params *PlaybackSigningKeyListParams) *Iter[*PlaybackSigningKey] {
	if params == nil {
		params = &PlaybackSigningKeyListParams{}
	}
	return newIter(ctx, func(ctx context.Context, _ string) ([]*PlaybackSigningKey, string, error) {
		req := proto.Clone(params).(*PlaybackSigningKeyListParams)
		resp, err := p.client.List(ctx, connect.NewRequest(req))
		if err != nil {
			return nil, "", fromConnectError(err)
		}
		return resp.Msg.GetKeys(), "", nil
	})
}

// Rotate replaces a key (params.Id): it creates a NEW key, with a new id and
// a new secret (Key and Secret on the result), and makes the old one
// (Previous) expire after params.ExpirePreviousIn seconds (default 86400,
// range 0 to 604800), so tokens it signed keep working while your servers
// switch over. Store both the new id and the new secret: the id goes in the
// token header's kid. The secret is shown only here.
//
// ExpirePreviousIn 0 stops every token the old key signed from opening the
// player; this is how issued tokens are revoked. A page that is already open
// keeps playing until its stream URLs expire (the earlier of the token's exp
// and 6 hours after that page load).
//
// A key can be rotated once. Rotating it again is refused with
// failed_precondition, code playback_signing_key_already_rotated (or
// playback_signing_key_expired once it has expired), so a retry never
// rotates twice. If you get that refusal after a network failure, the
// earlier attempt rotated the key and its secret was lost with the response:
// find the key whose RotatedFrom is params.Id in List and rotate that one.
func (p *PlaybackSigningKeys) Rotate(ctx context.Context, params *PlaybackSigningKeyRotateParams) (*PlaybackSigningKeyRotateResult, error) {
	if params == nil {
		params = &PlaybackSigningKeyRotateParams{}
	}
	resp, err := p.client.Rotate(ctx, connect.NewRequest(params))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg, nil
}

// Delete expires a key (`psk_*`) now: every token it signed stops opening the
// player. A page that is already open keeps playing until its stream URLs
// expire (the earlier of the token's exp and 6 hours after that page load).
// The key stays listed with status "expired"; it is returned as it is now. An
// unknown ID is a *NotFoundError with code playback_signing_key_not_found.
func (p *PlaybackSigningKeys) Delete(ctx context.Context, id string) (*PlaybackSigningKey, error) {
	resp, err := p.client.Delete(ctx, connect.NewRequest(&v1.DeletePlaybackSigningKeyRequest{Id: id}))
	if err != nil {
		return nil, fromConnectError(err)
	}
	return resp.Msg.GetKey(), nil
}
