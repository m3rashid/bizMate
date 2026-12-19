package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/jobs"
	"bizMate/internal/services/notifications"

	"github.com/google/uuid"
)

type JobKind string

const (
	JobKindRun            JobKind = "run"
	JobKindApprovalResume JobKind = "approval_resume"
	JobKindUndo           JobKind = "undo"
)

type Job struct {
	Kind        JobKind   `json:"kind"`
	RunID       uuid.UUID `json:"run_id"`
	ActionID    uuid.UUID `json:"action_id,omitempty"`
	WorkspaceID uuid.UUID `json:"workspace_id,omitempty"`
}

// agentQueue is set once at startup; when nil the API executes runs inline, keeping single-process dev working.
var agentQueue jobs.Queue

func SetQueue(q jobs.Queue) {
	agentQueue = q
}

// sendJob runs inline when no queue is configured, otherwise enqueues the job for a worker.
func sendJob(ctx context.Context, job Job, inline func()) {
	if agentQueue == nil {
		go inline()
		return
	}

	body, err := json.Marshal(job)
	if err != nil {
		return
	}
	if err := agentQueue.Send(ctx, body); err != nil {
		// the run stays queued; a reconciler can re-send it later
		log.Println("agent: enqueue "+string(job.Kind)+" failed:", err)
	}
}

func StartRun(ctx context.Context, queries *repository.Queries, runID uuid.UUID) {
	sendJob(ctx, Job{Kind: JobKindRun, RunID: runID}, func() {
		ExecuteRun(context.Background(), queries, runID)
	})
}

func StartApprovalResume(ctx context.Context, queries *repository.Queries, actionID uuid.UUID) {
	sendJob(ctx, Job{Kind: JobKindApprovalResume, ActionID: actionID}, func() {
		ExecuteApprovedAction(context.Background(), queries, actionID)
	})
}

func StartUndo(ctx context.Context, queries *repository.Queries, workspaceID, actionID uuid.UUID) {
	sendJob(ctx, Job{Kind: JobKindUndo, WorkspaceID: workspaceID, ActionID: actionID}, func() {
		_, _ = ExecuteUndo(context.Background(), queries, workspaceID, actionID)
	})
}

type WorkerOptions struct {
	Concurrency int
}

func RunWorker(ctx context.Context, q jobs.Queue, opts WorkerOptions) {
	concurrency := opts.Concurrency
	if concurrency < 1 {
		concurrency = 1
	}

	// scheduled runs are dispatched from the process that executes runs
	StartScheduler(ctx, q)
	StartReconciler(ctx)

	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup

	for ctx.Err() == nil {
		messages, err := q.Receive(ctx, concurrency)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			continue
		}
		for _, message := range messages {
			sem <- struct{}{}
			wg.Add(1)
			go func(m jobs.QueueMessage) {
				defer wg.Done()
				defer func() { <-sem }()
				handleQueueMessage(ctx, q, m)
			}(message)
		}
	}

	wg.Wait()
}

func handleQueueMessage(ctx context.Context, q jobs.Queue, message jobs.QueueMessage) {
	var job Job
	if err := json.Unmarshal(message.Body, &job); err != nil {
		_ = q.Delete(ctx, message.ReceiptHandle)
		return
	}

	// keep the message invisible while the job works: a long run outlives one extension, and a redelivery could re-claim it.
	_ = q.Extend(ctx, message.ReceiptHandle, 2*time.Minute)
	heartbeatDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-heartbeatDone:
				return
			case <-ticker.C:
				_ = q.Extend(ctx, message.ReceiptHandle, 2*time.Minute)
			}
		}
	}()

	err := runJobSafely(ctx, job)
	close(heartbeatDone)
	if err != nil {
		log.Println("agent: job failed:", err)
	}

	// on shutdown, leave the message for a retry after restart
	if ctx.Err() != nil {
		return
	}
	_ = q.Delete(ctx, message.ReceiptHandle)
}

// notifyUndoOutcome tells the owner why an undo failed; the endpoint only acknowledges and the result is invisible.
func notifyUndoOutcome(ctx context.Context, queries *repository.Queries, actionID uuid.UUID, undoErr error) {
	if undoErr != nil && !errors.Is(undoErr, ErrUndoConflict) {
		return
	}
	action, err := queries.GetAgentAction(ctx, actionID)
	if err != nil {
		return
	}
	run, err := queries.GetAgentRun(ctx, action.RunID)
	if err != nil {
		return
	}
	agentName := "Your agent"
	if agentRow, err := queries.GetAgentById(ctx, run.AgentID); err == nil {
		agentName = agentRow.Name
	}
	title, body := "Action undone", agentName+"'s change was reverted."
	if undoErr != nil {
		title, body = "Undo failed", agentName+"'s change could not be undone because the object changed."
	}
	// the approvals screen is gone: the agent panel on the workspace home is where the run is reviewed
	notifications.NotifyAgentUser(ctx, queries, run.WorkspaceID, run.OwnerID, title, body, "/app/"+run.WorkspaceID.String(), actionID)
}

// runJobSafely keeps one bad tool or model response from killing the whole worker process.
func runJobSafely(ctx context.Context, job Job) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("panic: %v", recovered)
		}
	}()
	return processJob(ctx, job)
}

func processJob(ctx context.Context, job Job) error {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return err
	}
	queries := repository.New(pgConn)

	switch job.Kind {
	case JobKindRun:
		ExecuteRun(ctx, queries, job.RunID)
	case JobKindApprovalResume:
		ExecuteApprovedAction(ctx, queries, job.ActionID)
	case JobKindUndo:
		_, err := ExecuteUndo(ctx, queries, job.WorkspaceID, job.ActionID)
		notifyUndoOutcome(ctx, queries, job.ActionID, err)
		return err
	default:
		return errors.New("unknown agent job kind")
	}
	return nil
}
