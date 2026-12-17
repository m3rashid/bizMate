package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/mongostore"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/agents"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/platform/storage"
	"bizMate/internal/services/credits"
	"bizMate/internal/services/retention"
)

func main() {
	env.SetupEnv("cmd/agent-worker/.env.local")
	if !env.Env.AgentsEnabled {
		log.Println("AGENTS_ENABLED=false: agent worker exiting")
		return
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		log.Fatal(err)
	}
	defer pgConn.Close()

	mongoDB, err := dbx.GetMongoDB()
	if err != nil {
		log.Fatal(err)
	}
	if err := mongostore.CreateMongoCollectionIndices(context.Background(), mongoDB); err != nil {
		log.Fatal("create MongoDB indexes: ", err)
	}
	if err := mongostore.EnsureActivityTTL(context.Background(), mongoDB, env.Env.RetentionEnabled); err != nil {
		log.Fatal("configure activity retention: ", err)
	}

	jobs.InitLogsLocalPubSub()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	agents.ListenForRunNotifications(ctx, pgConn)
	if env.Env.RetentionEnabled {
		retention.StartWorker(ctx, repository.New(pgConn), retention.DefaultConfig())
	}
	go runCreditMaintenance(ctx)

	if !env.Env.AgentQueueEnabled {
		log.Fatal("AGENT_QUEUE_ENABLED must be true for the agent worker")
	}
	if env.Env.AgentJobsQueueUrl == "" {
		log.Fatal("AGENT_JOBS_QUEUE_URL must be set when AGENT_QUEUE_ENABLED=true")
	}
	sqsClient, err := storage.GetSqsClient()
	if err != nil {
		log.Fatal(err)
	}
	q := jobs.NewSQSQueue(sqsClient, env.Env.AgentJobsQueueUrl)

	agents.RunWorker(ctx, q, agents.WorkerOptions{Concurrency: env.Env.AgentWorkerConcurrency})
}

// runCreditMaintenance releases leaked reservations and reports ledger drift; row locks serialize concurrent workers.
func runCreditMaintenance(ctx context.Context) {
	run := func() {
		if released, err := credits.ReleaseStaleReservations(ctx); err == nil && released > 0 {
			log.Printf("credits: released %d stale reservations", released)
		}
		if drift, err := credits.Reconcile(ctx); err == nil && len(drift) > 0 {
			log.Printf("credits: ledger drift on %d accounts: %+v", len(drift), drift)
		}
	}
	run()
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}
