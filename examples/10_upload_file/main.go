// Upload a local video file to hosting, print progress, and wait until it is
// ready to play.
//
// Usage: 10_upload_file <path> [title]
//
// Needs TRANSCODELY_API_KEY. Files up to one part (25 MiB by default) go up as
// a single PUT; larger files use a multipart upload with several parts in
// flight, retried per part. Press Ctrl-C to stop: parts in flight are
// canceled and a multipart upload is aborted server-side.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"time"

	"github.com/transcodely/transcodely-go"
	"google.golang.org/protobuf/proto"
)

func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: 10_upload_file <path> [title]")
	}
	path := os.Args[1]

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	client, err := transcodely.New(os.Getenv("TRANSCODELY_API_KEY"))
	if err != nil {
		log.Fatal(err)
	}

	params := &transcodely.PutFileParams{
		OnProgress: func(p transcodely.UploadProgress) {
			fmt.Printf("\ruploaded %3d%% (%d/%d parts)", p.Percent, p.PartsCompleted, p.TotalParts)
		},
	}
	if len(os.Args) > 2 {
		params.Video = &transcodely.UploadCreateParams{Title: proto.String(os.Args[2])}
	}

	video, err := client.Uploads.PutFile(ctx, path, params)
	fmt.Println()
	if err != nil {
		var upErr *transcodely.UploadError
		if errors.As(err, &upErr) && upErr.HTTPStatus() != 0 {
			log.Fatalf("upload failed (storage answered HTTP %d): %v", upErr.HTTPStatus(), err)
		}
		log.Fatalf("upload failed: %v", err)
	}
	fmt.Printf("uploaded %s, now %s\n", video.GetId(), video.GetStatus())

	ready, err := client.Videos.WaitUntilReady(ctx, video.GetId(), &transcodely.WaitOptions{Timeout: 30 * time.Minute})
	if err != nil {
		var failed *transcodely.VideoFailedError
		var timeout *transcodely.WaitTimeoutError
		switch {
		case errors.As(err, &failed):
			log.Fatalf("video %s did not become ready: %v", video.GetId(), err)
		case errors.As(err, &timeout):
			log.Fatalf("still processing after 30 minutes; check again later: %v", err)
		}
		log.Fatal(err)
	}
	fmt.Printf("ready: %s\n", ready.GetPlaybackUrl())
}
