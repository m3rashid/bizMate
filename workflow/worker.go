package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// WorkerOptions tunes one worker process. Zero values fall back to the
// defaults below.
type WorkerOptions struct {
	Concurrency       int
	VisibilityTimeout time.Duration
	MaxRunDuration    time.Duration
	MaxReceiveCount   int
}

func (opts WorkerOptions) withDefaults() WorkerOptions {
	if opts.Concurrency < 1 {
		opts.Concurrency = 5
	}
	if opts.VisibilityTimeout <= 0 {
		opts.VisibilityTimeout = time.Minute
	}
	if opts.MaxRunDuration <= 0 {
		opts.MaxRunDuration = 10 * time.Minute
	}
	if opts.MaxReceiveCount <= 0 {
		opts.MaxReceiveCount = 5
	}
	return opts
}

// RunWorker consumes run jobs until ctx is canceled. Each message is claimed in
// Postgres before it executes, so a redelivered message is a no-op.
func RunWorker(ctx context.Context, queries *repository.Queries, queue utils.Queue, opts WorkerOptions) {
	opts = opts.withDefaults()
	go runScheduler(ctx, queries)

	slots := make(chan struct{}, opts.Concurrency)
	var inFlight sync.WaitGroup

	for ctx.Err() == nil {
		messages, err := queue.Receive(ctx, opts.Concurrency)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			logWarning("workflow_queue_receive_failed", "", uuid.Nil, repository.WorkflowObjectType, repository.LogData{"error": err.Error()})
			sleepContext(ctx, time.Second)
			continue
		}
		for _, message := range messages {
			select {
			case slots <- struct{}{}:
			case <-ctx.Done():
				inFlight.Wait()
				return
			}
			inFlight.Add(1)
			go func(message utils.QueueMessage) {
				defer inFlight.Done()
				defer func() { <-slots }()
				safeHandleMessage(ctx, queries, queue, message, opts)
			}(message)
		}
	}
	inFlight.Wait()
}

func safeHandleMessage(ctx context.Context, queries *repository.Queries, queue utils.Queue, message utils.QueueMessage, opts WorkerOptions) {
	job, ok := decodeJob(message.Body)
	defer func() {
		recovered := recover()
		if recovered == nil {
			return
		}
		msg := fmt.Sprintf("workflow worker panic: %v", recovered)
		workspaceID, wsErr := uuid.Parse(job.WorkspaceID)
		if ok && wsErr == nil {
			if runID, runErr := uuid.Parse(job.RunID); runErr == nil {
				_ = queries.FailWorkflowRun(context.Background(), repository.FailWorkflowRunParams{ID: runID, WorkspaceID: workspaceID, Error: &msg})
			}
		}
		_ = queue.Delete(context.Background(), message.ReceiptHandle)
		logError("workflow_worker_panic", "", workspaceID, repository.WorkflowObjectType, repository.LogData{"error": msg, "run_id": job.RunID})
	}()
	if !ok {
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}
	handleMessage(ctx, queries, queue, message, job, opts)
}

func decodeJob(body []byte) (Job, bool) {
	job := Job{}
	if err := json.Unmarshal(body, &job); err != nil || job.RunID == "" || job.WorkspaceID == "" {
		return job, false
	}
	return job, true
}

func handleMessage(ctx context.Context, queries *repository.Queries, queue utils.Queue, message utils.QueueMessage, job Job, opts WorkerOptions) {
	if job.NodeID != "" {
		handleNodeMessage(ctx, queries, queue, message, job, opts)
		return
	}
	runID, err := uuid.Parse(job.RunID)
	workspaceID, wsErr := uuid.Parse(job.WorkspaceID)
	if err != nil || wsErr != nil {
		// malformed message: drop it instead of redelivering forever
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}

	if message.ReceiveCount > opts.MaxReceiveCount {
		msg := "run exceeded the maximum number of attempts"
		_ = queries.FailWorkflowRun(ctx, repository.FailWorkflowRunParams{ID: runID, WorkspaceID: workspaceID, Error: &msg})
		_ = queue.Delete(ctx, message.ReceiptHandle)
		logError("workflow_run_poisoned", "", workspaceID, repository.WorkflowObjectType, repository.LogData{"error": msg, "run_id": job.RunID})
		return
	}

	run, err := queries.ClaimWorkflowRun(ctx, repository.ClaimWorkflowRunParams{ID: runID, WorkspaceID: workspaceID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// already claimed or finished: a duplicate delivery. If the run is
			// still alive elsewhere, retry the message once it may be stale
			// instead of dropping it (a crashed worker leaves it running).
			existing, getErr := queries.GetWorkflowRunById(ctx, repository.GetWorkflowRunByIdParams{ID: runID, WorkspaceID: workspaceID})
			if getErr != nil || isTerminalRunStatus(existing.Status) {
				_ = queue.Delete(ctx, message.ReceiptHandle)
				return
			}
			_ = queue.Extend(ctx, message.ReceiptHandle, staleRunAfter)
			return
		}
		// transient: leave the message for redelivery
		logWarning("workflow_claim_failed", "", workspaceID, repository.WorkflowObjectType, repository.LogData{"error": err.Error(), "run_id": job.RunID})
		return
	}

	wf, err := queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: run.WorkflowID, WorkspaceID: run.WorkspaceID})
	if err != nil {
		msg := "workflow no longer exists"
		_ = queries.FailWorkflowRun(ctx, repository.FailWorkflowRunParams{ID: run.ID, WorkspaceID: run.WorkspaceID, Error: &msg})
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}
	if run.DeadlineAt.Valid && now().After(run.DeadlineAt.Time) {
		msg := "run exceeded its maximum lifetime"
		_ = queries.FailWorkflowRun(ctx, repository.FailWorkflowRunParams{ID: run.ID, WorkspaceID: run.WorkspaceID, Error: &msg})
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}
	if !run.GraphSnapshot.IsEmpty() {
		if !applyGraphConditions(ctx, queries, wf, run) {
			_ = queue.Delete(ctx, message.ReceiptHandle)
			return
		}
		startGraphRun(ctx, queries, queue, run)
		_ = queue.Delete(ctx, message.ReceiptHandle)
		return
	}

	touch := func() {
		_ = queries.TouchWorkflowRun(context.Background(), repository.TouchWorkflowRunParams{ID: run.ID, WorkspaceID: run.WorkspaceID})
	}
	stopHeartbeat := startHeartbeat(ctx, queue, message.ReceiptHandle, opts.VisibilityTimeout, touch)
	runCtx, cancel := context.WithTimeout(ctx, opts.MaxRunDuration)
	ExecuteRun(runCtx, queries, wf, run)
	cancel()
	stopHeartbeat()
	_ = queue.Delete(ctx, message.ReceiptHandle)
}

func isTerminalRunStatus(status string) bool {
	return status == RunStatusSuccess || status == RunStatusFailed || status == RunStatusSkipped || status == RunStatusCanceled
}

// staleRunAfter must stay in sync with the reclaim interval in ClaimWorkflowRun.
const staleRunAfter = 15 * time.Minute

// startHeartbeat keeps the message invisible to other workers while the run
// executes, refreshes the run's claimed_at so it is not reclaimed, and returns
// a stop function.
func startHeartbeat(ctx context.Context, queue utils.Queue, receiptHandle string, visibility time.Duration, touch func()) func() {
	done := make(chan struct{})
	every := visibility / 3
	if every < time.Second {
		every = time.Second
	}
	go func() {
		ticker := time.NewTicker(every)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = queue.Extend(ctx, receiptHandle, visibility)
				touch()
			}
		}
	}()
	return func() { close(done) }
}

// runScheduler re-enqueues work that lives in Postgres rather than the queue:
// waiting runs whose resume time passed, schedule slots and runs whose queue
// message was lost. Every instance may tick; idempotency keys and the claim
// make that safe.
func runScheduler(ctx context.Context, queries *repository.Queries) {
	ticker := time.NewTicker(workflowWorkerInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ReconcileQueuedRuns(ctx, queries)
			ResumeDueWorkflowRunNodes(ctx, queries)
			ResumeWaitingRuns(ctx, queries)
			RunScheduledWorkflows(ctx, queries)
		}
	}
}

// ReconcileQueuedRuns re-sends runs stuck in queued, e.g. when the API created
// the run but the SQS send failed.
func ReconcileQueuedRuns(ctx context.Context, queries *repository.Queries) {
	if jobQueue == nil {
		return
	}
	runs, err := queries.ListStaleQueuedWorkflowRuns(ctx)
	if err != nil {
		return
	}
	for _, run := range runs {
		_ = enqueueRun(run)
	}
}

func sleepContext(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
