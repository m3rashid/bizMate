package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"bizMate/agents"
	"bizMate/repository"
	"bizMate/services/retention"
	"bizMate/utils"
)

func main() {
	utils.SetupEnv("cmd/agent-worker/.env.local")

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		log.Fatal(err)
	}
	defer pgConn.Close()

	mongoDB, err := utils.GetMongoDB()
	if err != nil {
		log.Fatal(err)
	}
	if err := repository.CreateMongoCollectionIndices(context.Background(), mongoDB); err != nil {
		log.Fatal("create MongoDB indexes: ", err)
	}
	if err := repository.EnsureActivityTTL(context.Background(), mongoDB, utils.Env.RetentionEnabled); err != nil {
		log.Fatal("configure activity retention: ", err)
	}

	utils.InitLogsLocalPubSub()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	agents.ListenForRunNotifications(ctx, pgConn)
	if utils.Env.RetentionEnabled {
		retention.StartWorker(ctx, repository.New(pgConn), retention.DefaultConfig())
	}

	if !utils.Env.AgentQueueEnabled {
		log.Fatal("AGENT_QUEUE_ENABLED must be true for the agent worker")
	}
	if utils.Env.AgentJobsQueueUrl == "" {
		log.Fatal("AGENT_JOBS_QUEUE_URL must be set when AGENT_QUEUE_ENABLED=true")
	}
	sqsClient, err := utils.GetSqsClient()
	if err != nil {
		log.Fatal(err)
	}
	q := utils.NewSQSQueue(sqsClient, utils.Env.AgentJobsQueueUrl)

	agents.RunWorker(ctx, q, agents.WorkerOptions{Concurrency: utils.Env.AgentWorkerConcurrency})
}
