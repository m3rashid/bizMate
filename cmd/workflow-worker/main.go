// The workflow worker: pulls run jobs from SQS, claims each run in Postgres and
// executes it. It never serves HTTP, so it has no public surface.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"bizMate/repository"
	"bizMate/utils"
	"bizMate/workflow"
)

func main() {
	utils.SetupEnv("cmd/workflow-worker/.env.local")
	utils.InitLogsLocalPubSub()

	if !utils.Env.WorkflowQueueEnabled || utils.Env.WorkflowJobsQueueUrl == "" {
		log.Fatal("the workflow worker needs WORKFLOW_QUEUE_ENABLED=true and WORKFLOW_JOBS_QUEUE_URL")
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
	jobQueue := utils.NewSQSQueue(sqsClient, utils.Env.WorkflowJobsQueueUrl)
	workflow.SetQueue(jobQueue)
	if utils.Env.WorkflowCommandsQueueUrl != "" {
		// domain writes are requested from the API; without it the worker
		// executes them itself
		workflow.SetCommandQueue(utils.NewSQSQueue(sqsClient, utils.Env.WorkflowCommandsQueueUrl))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	workflow.RunWorker(ctx, repository.New(pgConn), jobQueue, workflow.WorkerOptions{
		Concurrency: utils.Env.WorkflowWorkerConcurrency,
	})
}
