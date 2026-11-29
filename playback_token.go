package transcodely

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"time"
	"unicode"
	"unicode/utf8"
)

// Playback token limits, the same as the API's (VideoService.CreatePlaybackToken
// and the player's token check).
const (
	// DefaultPlaybackTokenExpiresIn is the lifetime, in seconds, of a token
	// signed without PlaybackTokenParams.ExpiresIn: 4 hours, long enough for a
	// lesson plus pauses.
	DefaultPlaybackTokenExpiresIn = 14400
	// MinPlaybackTokenExpiresIn and MaxPlaybackTokenExpiresIn bound
	// PlaybackTokenParams.ExpiresIn, in seconds (1 minute to 24 hours).
	MinPlaybackTokenExpiresIn = 60
	MaxPlaybackTokenExpiresIn = 86400
)

const (
	playbackTokenPrefix       = "ptk_"
	maxPlaybackKeyIDLength    = 64
	maxViewerIDLength         = 128
	maxViewerIDJSONBytes      = 512
	maxOverlayTextLength      = 80
	minPlaybackCompleteAt     = 0.1
	maxPlaybackCompleteAt     = 1.0
	playbackTokenErrPrefix    = "transcodely: playback token: "
	playbackTokenResolutionsS = `"480p", "720p", "1080p", "1440p" or "2160p"`
)

var playbackTokenResolutions = map[string]bool{
	"480p": true, "720p": true, "1080p": true, "1440p": true, "2160p": true,
}

// PlaybackTokenParams are the inputs of [SignPlaybackToken].
type PlaybackTokenParams struct {
	// KeyID is the playback signing key's id (`psk_*`). It goes in the token
	// header's kid. Required.
	KeyID string
	// Secret is the key's whole secret string, "pss_" prefix included, as
	// shown once by [PlaybackSigningKeys.Create] or [PlaybackSigningKeys.Rotate].
	// It is used verbatim as the HMAC key (UTF-8 bytes), never decoded.
	// Required.
	Secret string
	// VideoID is the video the token plays (`vid_*`). Required.
	VideoID string
	// ViewerID is your own opaque identifier for the viewer (the token's
	// "sub"): 1 to 128 characters, at most 512 bytes once JSON-encoded, no
	// control characters. It enables viewer progress and cross-device resume.
	// Not an email address or a name: anyone who sees the token can read it.
	// Optional; "" leaves it out.
	ViewerID string
	// ExpiresIn is the token's lifetime in seconds, 60 to 86400. 0 means
	// [DefaultPlaybackTokenExpiresIn] (4 hours). Playback that runs past the
	// expiry stops.
	ExpiresIn int
	// OverlayText is drawn over the video (the token's "ovl"), 1 to 80
	// characters, for example the viewer's email address. Anyone who sees the
	// token can read it. Optional; "" leaves it out.
	OverlayText string
	// MaxResolution is the highest rendition the player may select (the
	// token's "mr"): "480p", "720p", "1080p", "1440p" or "2160p". Optional; ""
	// means no cap.
	MaxResolution string
	// CompleteAt is the share of the video the viewer must play before their
	// progress record is completed and video.viewer.completed fires (the
	// token's "cmp"), 0.1 to 1.0. Optional; nil means the server's default,
	// 0.9.
	CompleteAt *float64
	// Now is the signing time; exp is Now plus ExpiresIn. Zero means
	// time.Now(). Set it only in tests.
	Now time.Time
}

// playbackTokenHeader and playbackTokenClaims mirror the API's playbacktoken
// package: field order is the JSON key order, so tokens are byte-identical to
// the ones the API and the other SDKs sign (the shared test vector).
type playbackTokenHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
	Typ string `json:"typ"`
}

type playbackTokenClaims struct {
	VideoID       string   `json:"vid"`
	ViewerID      string   `json:"sub,omitempty"`
	ExpiresAt     int64    `json:"exp"`
	Overlay       string   `json:"ovl,omitempty"`
	MaxResolution string   `json:"mr,omitempty"`
	CompleteAt    *float64 `json:"cmp,omitempty"`
}

// SignPlaybackToken signs a playback token on your own server, with no
// network call: a compact JWT signed with HS256 with the literal prefix
// "ptk_", which the hosted player accepts exactly like one minted by
// [Videos.CreatePlaybackToken]. Pass it to the player page as the token query
// parameter: https://play.transcodely.com/v/{video_id}?token=ptk_…
//
// Parameters are checked as the API checks them; a value out of range is an
// error, never clamped. Errors name the field and never contain the secret,
// the token or any input value. The token is a credential: never log it.
func SignPlaybackToken(params PlaybackTokenParams) (string, error) {
	if params.KeyID == "" || len(params.KeyID) > maxPlaybackKeyIDLength {
		return "", playbackTokenError("KeyID is required: a playback signing key id (psk_…), at most 64 characters")
	}
	if params.Secret == "" {
		return "", playbackTokenError("Secret is required (the signing key's whole pss_… secret)")
	}
	if params.VideoID == "" {
		return "", playbackTokenError("VideoID is required")
	}
	expiresIn := params.ExpiresIn
	if expiresIn == 0 {
		expiresIn = DefaultPlaybackTokenExpiresIn
	}
	if expiresIn < MinPlaybackTokenExpiresIn || expiresIn > MaxPlaybackTokenExpiresIn {
		return "", playbackTokenError("ExpiresIn must be 60 to 86400 seconds")
	}
	if params.ViewerID != "" {
		if err := checkViewerID(params.ViewerID); err != nil {
			return "", err
		}
	}
	if params.OverlayText != "" {
		if n := utf8.RuneCountInString(params.OverlayText); n > maxOverlayTextLength {
			return "", playbackTokenError("OverlayText must be 1 to 80 characters")
		}
	}
	if params.MaxResolution != "" && !playbackTokenResolutions[params.MaxResolution] {
		return "", playbackTokenError("MaxResolution must be " + playbackTokenResolutionsS)
	}
	if c := params.CompleteAt; c != nil && (math.IsNaN(*c) || *c < minPlaybackCompleteAt || *c > maxPlaybackCompleteAt) {
		return "", playbackTokenError("CompleteAt must be a number from 0.1 to 1.0")
	}

	now := params.Now
	if now.IsZero() {
		now = time.Now()
	}
	header, err := marshalCompactJSON(playbackTokenHeader{Alg: "HS256", Kid: params.KeyID, Typ: "JWT"})
	if err != nil {
		return "", playbackTokenError("header could not be encoded")
	}
	claims, err := marshalCompactJSON(playbackTokenClaims{
		VideoID:       params.VideoID,
		ViewerID:      params.ViewerID,
		ExpiresAt:     now.Unix() + int64(expiresIn),
		Overlay:       params.OverlayText,
		MaxResolution: params.MaxResolution,
		CompleteAt:    params.CompleteAt,
	})
	if err != nil {
		return "", playbackTokenError("claims could not be encoded")
	}
	b64 := base64.RawURLEncoding
	in := b64.EncodeToString(header) + "." + b64.EncodeToString(claims)
	mac := hmac.New(sha256.New, []byte(params.Secret))
	mac.Write([]byte(in))
	return playbackTokenPrefix + in + "." + b64.EncodeToString(mac.Sum(nil)), nil
}

// checkViewerID applies the API's rules for a token's sub, in the API's
// order: 1 to 128 characters (Unicode code points), at most 512 bytes once
// JSON-encoded, valid UTF-8 without control characters (C0, DEL, C1).
func checkViewerID(id string) error {
	if n := utf8.RuneCountInString(id); n > maxViewerIDLength {
		return playbackTokenError("ViewerID must be 1 to 128 characters")
	}
	enc, err := marshalCompactJSON(id)
	if err != nil || len(enc)-2 > maxViewerIDJSONBytes {
		return playbackTokenError("ViewerID is longer than 512 bytes once JSON-encoded; use an id of letters, digits, '-' and '_'")
	}
	if !utf8.ValidString(id) {
		return playbackTokenError("ViewerID must be valid UTF-8")
	}
	for _, r := range id {
		if unicode.IsControl(r) {
			return playbackTokenError("ViewerID must not contain control characters (such as NUL, tab or line breaks)")
		}
	}
	return nil
}

// marshalCompactJSON is json.Marshal without HTML escaping: &, < and > stay
// literal, / is never escaped and non-ASCII is written as UTF-8, exactly as
// the API's own signer (and PHP's json_encode with JSON_UNESCAPED_SLASHES |
// JSON_UNESCAPED_UNICODE) writes them. Like the API, U+2028 and U+2029 are
// written as \u2028 and \u2029.
func marshalCompactJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func playbackTokenError(msg string) error {
	return errors.New(playbackTokenErrPrefix + msg)
}
