// The thumbnail worker: S3 object-created events become thumbnail jpgs; no HTTP, no API, only queue, Postgres and S3.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"bizMate/repository"
	"bizMate/thumbnails"
	"bizMate/utils"
)

func main() {
	utils.SetupEnv("cmd/thumbnail-worker/.env.local")

	if !utils.Env.ThumbnailQueueEnabled || utils.Env.ThumbnailJobsQueueUrl == "" {
		log.Fatal("the thumbnail worker needs THUMBNAIL_QUEUE_ENABLED=true and THUMBNAIL_JOBS_QUEUE_URL")
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		log.Fatal(err)
	}
	defer pgConn.Close()
	sqsClient, err := utils.GetSqsClient()
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	thumbnails.RunWorker(ctx, repository.New(pgConn), sqsClient, utils.Env.ThumbnailJobsQueueUrl)
}
