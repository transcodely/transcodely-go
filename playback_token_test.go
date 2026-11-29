package transcodely

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

// The shared test vector (player CONTRACT.md §2.5, and the API's
// internal/services/playbacktoken/vector_test.go). Every SDK and the
// WordPress plugin reproduce it byte for byte.
const (
	vectorKeyID    = "psk_testvector0001"
	vectorSecret   = "pss_dGVzdC12ZWN0b3Itc2VjcmV0LWRvLW5vdC11c2UtMDE"
	vectorVideoID  = "vid_testvector0001"
	vectorViewerID = "user_8841"
	vectorOverlay  = "ana@example.com"
	vectorMaxRes   = "1080p"
	vectorNow      = 1800000000
	vectorExpected = "ptk_eyJhbGciOiJIUzI1NiIsImtpZCI6InBza190ZXN0dmVjdG9yMDAwMSIsInR5cCI6IkpXVCJ9.eyJ2aWQiOiJ2aWRfdGVzdHZlY3RvcjAwMDEiLCJzdWIiOiJ1c2VyXzg4NDEiLCJleHAiOjE4MDAwMTQ0MDAsIm92bCI6ImFuYUBleGFtcGxlLmNvbSIsIm1yIjoiMTA4MHAifQ.fB9UQjBsfckJGZPX7uILOckTn24-15tnbm7KJq94VVo"
)

func vectorParams() PlaybackTokenParams {
	return PlaybackTokenParams{
		KeyID:         vectorKeyID,
		Secret:        vectorSecret,
		VideoID:       vectorVideoID,
		ViewerID:      vectorViewerID,
		ExpiresIn:     14400,
		OverlayText:   vectorOverlay,
		MaxResolution: vectorMaxRes,
		Now:           time.Unix(vectorNow, 0),
	}
}

func TestSignPlaybackToken_SharedVector(t *testing.T) {
	got, err := SignPlaybackToken(vectorParams())
	if err != nil {
		t.Fatalf("SignPlaybackToken: %v", err)
	}
	if got != vectorExpected {
		t.Errorf("token =\n%s\nwant\n%s", got, vectorExpected)
	}

	// ExpiresIn 0 is the 14400 s default, so the vector holds without it.
	p := vectorParams()
	p.ExpiresIn = 0
	if got, _ := SignPlaybackToken(p); got != vectorExpected {
		t.Errorf("default ExpiresIn token = %s, want the vector", got)
	}
}

// independentToken builds a token from hand-written JSON strings, with no
// call into the code under test.
func independentToken(t *testing.T, secret, headerJSON, claimsJSON string) string {
	t.Helper()
	b64 := base64.RawURLEncoding
	in := b64.EncodeToString([]byte(headerJSON)) + "." + b64.EncodeToString([]byte(claimsJSON))
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(in))
	return "ptk_" + in + "." + b64.EncodeToString(m.Sum(nil))
}

// &, <, > and / stay literal and non-ASCII is written as UTF-8, as the API's
// signer writes them (Go's default encoder would write & and <).
func TestSignPlaybackToken_NoHTMLEscapingAndUTF8(t *testing.T) {
	const overlay = "Ana & Bo <a/b> café ñ 東京"
	const viewer = "org/42&<x>"
	got, err := SignPlaybackToken(PlaybackTokenParams{
		KeyID: "psk_a1b2c3d4e5f6g7", Secret: "pss_s3cr3t-with/slash+plus", VideoID: "vid_a1b2c3d4e5f6g7",
		ViewerID: viewer, ExpiresIn: 600, OverlayText: overlay, Now: time.Unix(1700000000, 0),
	})
	if err != nil {
		t.Fatalf("SignPlaybackToken: %v", err)
	}
	want := independentToken(t, "pss_s3cr3t-with/slash+plus",
		`{"alg":"HS256","kid":"psk_a1b2c3d4e5f6g7","typ":"JWT"}`,
		`{"vid":"vid_a1b2c3d4e5f6g7","sub":"org/42&<x>","exp":1700000600,"ovl":"Ana & Bo <a/b> café ñ 東京"}`)
	if got != want {
		t.Errorf("token =\n%s\nwant\n%s", got, want)
	}
}

// Every optional claim, cmp included, in the API's key order.
func TestSignPlaybackToken_AllClaimsRoundTrip(t *testing.T) {
	cmp := 0.95
	got, err := SignPlaybackToken(PlaybackTokenParams{
		KeyID: "psk_k", Secret: "pss_x", VideoID: "vid_v", ViewerID: "u1", ExpiresIn: 86400,
		OverlayText: "o", MaxResolution: "2160p", CompleteAt: &cmp, Now: time.Unix(1000, 0),
	})
	if err != nil {
		t.Fatalf("SignPlaybackToken: %v", err)
	}
	want := independentToken(t, "pss_x",
		`{"alg":"HS256","kid":"psk_k","typ":"JWT"}`,
		`{"vid":"vid_v","sub":"u1","exp":87400,"ovl":"o","mr":"2160p","cmp":0.95}`)
	if got != want {
		t.Errorf("token =\n%s\nwant\n%s", got, want)
	}

	// Only the required claims: no sub, ovl, mr or cmp keys at all.
	got, err = SignPlaybackToken(PlaybackTokenParams{KeyID: "psk_k", Secret: "pss_x", VideoID: "vid_v", Now: time.Unix(1000, 0)})
	if err != nil {
		t.Fatalf("SignPlaybackToken: %v", err)
	}
	if want := independentToken(t, "pss_x", `{"alg":"HS256","kid":"psk_k","typ":"JWT"}`, `{"vid":"vid_v","exp":15400}`); got != want {
		t.Errorf("minimal token =\n%s\nwant\n%s", got, want)
	}

	// Decoding the signed segments gives back the exact JSON, and the
	// signature verifies with the secret recomputed here.
	parts := strings.Split(strings.TrimPrefix(got, "ptk_"), ".")
	if len(parts) != 3 {
		t.Fatalf("token has %d segments, want 3", len(parts))
	}
	claims, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || string(claims) != `{"vid":"vid_v","exp":15400}` {
		t.Errorf("claims = %s (%v)", claims, err)
	}
	m := hmac.New(sha256.New, []byte("pss_x"))
	m.Write([]byte(parts[0] + "." + parts[1]))
	if sig, _ := base64.RawURLEncoding.DecodeString(parts[2]); !hmac.Equal(sig, m.Sum(nil)) {
		t.Error("signature does not verify with the secret")
	}
}

// Characters are Unicode code points, as the API counts them: 128 four-byte
// emoji are 128 characters and exactly 512 bytes, so they are accepted.
func TestSignPlaybackToken_LimitsAcceptTheirBoundaries(t *testing.T) {
	base := PlaybackTokenParams{KeyID: "psk_k", Secret: "pss_x", VideoID: "vid_v", Now: time.Unix(1000, 0)}
	cmpLow, cmpHigh := 0.1, 1.0
	for name, mut := range map[string]func(*PlaybackTokenParams){
		"viewer 128 ascii":    func(p *PlaybackTokenParams) { p.ViewerID = strings.Repeat("a", 128) },
		"viewer 128 emoji":    func(p *PlaybackTokenParams) { p.ViewerID = strings.Repeat("😀", 128) },
		"overlay 80 accented": func(p *PlaybackTokenParams) { p.OverlayText = strings.Repeat("é", 80) },
		"expires 60":          func(p *PlaybackTokenParams) { p.ExpiresIn = 60 },
		"expires 86400":       func(p *PlaybackTokenParams) { p.ExpiresIn = 86400 },
		"cmp 0.1":             func(p *PlaybackTokenParams) { p.CompleteAt = &cmpLow },
		"cmp 1.0":             func(p *PlaybackTokenParams) { p.CompleteAt = &cmpHigh },
		"resolution 480":      func(p *PlaybackTokenParams) { p.MaxResolution = "480p" },
		"resolution 720":      func(p *PlaybackTokenParams) { p.MaxResolution = "720p" },
		"resolution 1440":     func(p *PlaybackTokenParams) { p.MaxResolution = "1440p" },
	} {
		p := base
		mut(&p)
		if _, err := SignPlaybackToken(p); err != nil {
			t.Errorf("%s: unexpected error %v", name, err)
		}
	}
}

const leakSecret = "pss_LEAKCANARYdGVzdC12ZWN0b3Itc2VjcmV0LWRv"

func TestSignPlaybackToken_Refusals(t *testing.T) {
	nan, low, high := math.NaN(), 0.05, 1.01
	cases := []struct {
		name  string
		mut   func(*PlaybackTokenParams)
		field string // the error must contain this (it names the field)
	}{
		{"empty key id", func(p *PlaybackTokenParams) { p.KeyID = "" }, "KeyID"},
		{"key id over 64", func(p *PlaybackTokenParams) { p.KeyID = "psk_" + strings.Repeat("a", 61) }, "KeyID"},
		{"empty secret", func(p *PlaybackTokenParams) { p.Secret = "" }, "Secret"},
		{"empty video id", func(p *PlaybackTokenParams) { p.VideoID = "" }, "VideoID"},
		{"viewer 129 characters", func(p *PlaybackTokenParams) { p.ViewerID = strings.Repeat("a", 129) }, "ViewerID must be 1 to 128 characters"},
		// 128 characters, but U+2028 is written \u2028 (6 bytes): 768 bytes.
		{"viewer over 512 JSON bytes", func(p *PlaybackTokenParams) { p.ViewerID = strings.Repeat("\u2028", 128) }, "longer than 512 bytes"},
		{"viewer NUL", func(p *PlaybackTokenParams) { p.ViewerID = "user\u0000x" }, "ViewerID must not contain control characters"},
		{"viewer DEL", func(p *PlaybackTokenParams) { p.ViewerID = "user\u007fx" }, "ViewerID must not contain control characters"},
		{"viewer C1 NEL", func(p *PlaybackTokenParams) { p.ViewerID = "user\u0085x" }, "ViewerID must not contain control characters"},
		{"viewer tab", func(p *PlaybackTokenParams) { p.ViewerID = "user\tx" }, "ViewerID"},
		{"viewer invalid UTF-8", func(p *PlaybackTokenParams) { p.ViewerID = "user\xffx" }, "ViewerID"},
		{"overlay 81 characters", func(p *PlaybackTokenParams) { p.OverlayText = strings.Repeat("é", 81) }, "OverlayText"},
		{"resolution 4k", func(p *PlaybackTokenParams) { p.MaxResolution = "4k" }, "MaxResolution"},
		{"resolution uppercase", func(p *PlaybackTokenParams) { p.MaxResolution = "1080P" }, "MaxResolution"},
		{"expires 59", func(p *PlaybackTokenParams) { p.ExpiresIn = 59 }, "ExpiresIn"},
		{"expires 86401", func(p *PlaybackTokenParams) { p.ExpiresIn = 86401 }, "ExpiresIn"},
		{"expires negative", func(p *PlaybackTokenParams) { p.ExpiresIn = -1 }, "ExpiresIn"},
		{"cmp NaN", func(p *PlaybackTokenParams) { p.CompleteAt = &nan }, "CompleteAt"},
		{"cmp 0.05", func(p *PlaybackTokenParams) { p.CompleteAt = &low }, "CompleteAt"},
		{"cmp 1.01", func(p *PlaybackTokenParams) { p.CompleteAt = &high }, "CompleteAt"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := vectorParams()
			p.Secret = leakSecret
			c.mut(&p)
			tok, err := SignPlaybackToken(p)
			if err == nil {
				t.Fatalf("no error, token issued")
			}
			if tok != "" {
				t.Error("a token was returned alongside the error")
			}
			if !strings.Contains(err.Error(), c.field) {
				t.Errorf("error %q does not name %s", err, c.field)
			}
		})
	}
}

// No signer error carries the secret or any input value, in any formatting.
func TestSignPlaybackToken_ErrorsNeverContainTheSecret(t *testing.T) {
	inputs := []func(*PlaybackTokenParams){
		func(p *PlaybackTokenParams) { p.KeyID = "" },
		func(p *PlaybackTokenParams) { p.KeyID = leakSecret + leakSecret },
		func(p *PlaybackTokenParams) { p.VideoID = "" },
		// The secret pasted into the wrong fields must not be echoed back.
		func(p *PlaybackTokenParams) { p.ViewerID = leakSecret + strings.Repeat("a", 128) },
		func(p *PlaybackTokenParams) { p.ViewerID = leakSecret + "\u0000" },
		func(p *PlaybackTokenParams) { p.OverlayText = leakSecret + strings.Repeat("a", 80) },
		func(p *PlaybackTokenParams) { p.MaxResolution = leakSecret },
		func(p *PlaybackTokenParams) { p.ExpiresIn = 59 },
	}
	for i, mut := range inputs {
		p := vectorParams()
		p.Secret = leakSecret
		mut(&p)
		_, err := SignPlaybackToken(p)
		if err == nil {
			t.Fatalf("case %d: no error", i)
		}
		for _, form := range []string{err.Error(), fmt.Sprintf("%v", err), fmt.Sprintf("%+v", err), fmt.Sprintf("%#v", err)} {
			if strings.Contains(form, "LEAKCANARY") {
				t.Errorf("case %d: error contains the secret: %s", i, form)
			}
		}
	}
}
