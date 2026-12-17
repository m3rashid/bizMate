// The thumbnail worker: S3 object-created events become thumbnail jpgs; no HTTP, no API, only queue, Postgres and S3.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/thumbnails"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/storage"
)

func main() {
	env.SetupEnv("cmd/thumbnail-worker/.env.local")

	if !env.Env.ThumbnailQueueEnabled || env.Env.ThumbnailJobsQueueUrl == "" {
		log.Fatal("the thumbnail worker needs THUMBNAIL_QUEUE_ENABLED=true and THUMBNAIL_JOBS_QUEUE_URL")
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		log.Fatal(err)
	}
	defer pgConn.Close()
	sqsClient, err := storage.GetSqsClient()
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	thumbnails.RunWorker(ctx, repository.New(pgConn), sqsClient, env.Env.ThumbnailJobsQueueUrl)
}
