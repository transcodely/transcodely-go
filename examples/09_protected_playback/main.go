// Protected playback for one viewer: sign a playback token on your server (no
// network call), or mint one with the API, then read how much of the video the
// viewer has played.
//
// Usage: 09_protected_playback <video_id> <viewer_id>
//
// Needs TRANSCODELY_API_KEY, plus TRANSCODELY_PLAYBACK_KEY_ID and
// TRANSCODELY_PLAYBACK_SECRET for local signing (create a key with
// client.PlaybackSigningKeys.Create; its secret is shown once). The token is
// a credential: this program prints only the player URL's host, never the
// token or the secret.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"

	"github.com/transcodely/transcodely-go"
	"google.golang.org/protobuf/proto"
)

func main() {
	if len(os.Args) < 3 {
		log.Fatal("usage: 09_protected_playback <video_id> <viewer_id>")
	}
	videoID, viewerID := os.Args[1], os.Args[2]
	ctx := context.Background()

	client, err := transcodely.New(os.Getenv("TRANSCODELY_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	// Sign locally with a key you created earlier.
	if keyID := os.Getenv("TRANSCODELY_PLAYBACK_KEY_ID"); keyID != "" {
		token, err := transcodely.SignPlaybackToken(transcodely.PlaybackTokenParams{
			KeyID:         keyID,
			Secret:        os.Getenv("TRANSCODELY_PLAYBACK_SECRET"),
			VideoID:       videoID,
			ViewerID:      viewerID,
			ExpiresIn:     4 * 60 * 60,
			OverlayText:   "ana@example.com",
			MaxResolution: "1080p",
		})
		if err != nil {
			log.Fatal(err)
		}
		src := "https://play.transcodely.com/v/" + videoID + "?token=" + url.QueryEscape(token)
		fmt.Printf("signed locally: iframe src ready (%d characters)\n", len(src))
	}

	// Or mint one with the API.
	minted, err := client.Videos.CreatePlaybackToken(ctx, &transcodely.VideoCreatePlaybackTokenParams{
		VideoId:  videoID,
		ViewerId: proto.String(viewerID),
	})
	if err != nil {
		log.Fatal(err)
	}
	if u, err := url.Parse(minted.GetPlayerUrl()); err == nil {
		fmt.Printf("minted: player on %s, expires %s\n", u.Host, minted.GetExpiresAt().AsTime())
	}

	// How much has this viewer played?
	progress, err := client.Videos.GetViewerProgress(ctx, &transcodely.VideoGetViewerProgressParams{
		VideoId:  videoID,
		ViewerId: viewerID,
	})
	var notFound *transcodely.NotFoundError
	switch {
	case errors.As(err, &notFound):
		fmt.Println("not started")
	case err != nil:
		log.Fatal(err)
	default:
		fmt.Printf("played %.0f s (%.0f%%), resume at %.0f s, completed %v\n",
			progress.GetPlayedSeconds(), 100*progress.GetPercentPlayed(),
			progress.GetPositionSeconds(), progress.GetCompleted())
	}
}
