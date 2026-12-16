package agents

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"sync"
	"time"

	"bizMate/repository"
	"bizMate/services/notifications"
	"bizMate/utils"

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

// agentQueue is set once at startup. When it is nil the API executes runs
// inline, which keeps single-process dev working.
var agentQueue utils.Queue

func SetQueue(q utils.Queue) {
	agentQueue = q
}

// StartRun enqueues a run, or executes it inline when no queue is configured.
func StartRun(ctx context.Context, queries *repository.Queries, runID uuid.UUID) {
	if agentQueue == nil {
		go ExecuteRun(context.Background(), queries, runID)
		return
	}

	body, err := json.Marshal(Job{Kind: JobKindRun, RunID: runID})
	if err != nil {
		return
	}
	if err := agentQueue.Send(ctx, body); err != nil {
		// the run stays queued; a reconciler can re-send it later
		log.Println("agent: enqueue run failed:", err)
	}
}

// StartApprovalResume continues an approved action, inline or via the queue.
func StartApprovalResume(ctx context.Context, queries *repository.Queries, actionID uuid.UUID) {
	if agentQueue == nil {
		go ExecuteApprovedAction(context.Background(), queries, actionID)
		return
	}

	body, err := json.Marshal(Job{Kind: JobKindApprovalResume, ActionID: actionID})
	if err != nil {
		return
	}
	if err := agentQueue.Send(ctx, body); err != nil {
		log.Println("agent: enqueue approval resume failed:", err)
	}
}

// StartUndo reverses an action in the worker, or inline when no queue is set.
func StartUndo(ctx context.Context, queries *repository.Queries, workspaceID, actionID uuid.UUID) {
	if agentQueue == nil {
		go func() {
			_, _ = ExecuteUndo(context.Background(), queries, workspaceID, actionID)
		}()
		return
	}

	body, err := json.Marshal(Job{Kind: JobKindUndo, WorkspaceID: workspaceID, ActionID: actionID})
	if err != nil {
		return
	}
	if err := agentQueue.Send(ctx, body); err != nil {
		log.Println("agent: enqueue undo failed:", err)
	}
}

type WorkerOptions struct {
	Concurrency int
}

// RunWorker consumes agent jobs until the context is canceled.
func RunWorker(ctx context.Context, q utils.Queue, opts WorkerOptions) {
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
			go func(m utils.QueueMessage) {
				defer wg.Done()
				defer func() { <-sem }()
				handleQueueMessage(ctx, q, m)
			}(message)
		}
	}

	wg.Wait()
}

func handleQueueMessage(ctx context.Context, q utils.Queue, message utils.QueueMessage) {
	var job Job
	if err := json.Unmarshal(message.Body, &job); err != nil {
		_ = q.Delete(ctx, message.ReceiptHandle)
		return
	}

	// keep the message invisible while the job works: one short extension is
	// outlived by a long run, and the redelivered message could re-claim the
	// run after an approval put it back to queued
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

	err := processJob(ctx, job)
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

// notifyUndoOutcome tells the owner why an undo did not apply: the endpoint
// only acknowledges the request, so the worker's result is otherwise invisible.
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
	notifications.NotifyAgentUser(ctx, queries, run.WorkspaceID, run.OwnerID, title, body, "/app/"+run.WorkspaceID.String()+"/approvals", actionID)
}

func processJob(ctx context.Context, job Job) error {
	pgConn, err := utils.GetPostgresDB()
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
