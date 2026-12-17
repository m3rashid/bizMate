// The workflow worker: pulls run jobs from SQS, claims each run in Postgres and executes it; it serves no HTTP.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/workflow"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/storage"
)

func main() {
	env.SetupEnv("cmd/workflow-worker/.env.local")
	jobs.InitLogsLocalPubSub()

	if !env.Env.WorkflowQueueEnabled || env.Env.WorkflowJobsQueueUrl == "" {
		log.Fatal("the workflow worker needs WORKFLOW_QUEUE_ENABLED=true and WORKFLOW_JOBS_QUEUE_URL")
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
	jobQueue := jobs.NewSQSQueue(sqsClient, env.Env.WorkflowJobsQueueUrl)
	workflow.SetQueue(jobQueue)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	workflow.RunWorker(ctx, repository.New(pgConn), jobQueue, workflow.WorkerOptions{
		Concurrency: env.Env.WorkflowWorkerConcurrency,
	})
}
