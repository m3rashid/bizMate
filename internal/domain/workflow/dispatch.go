package workflow

import (
	"context"
	"fmt"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Dispatch starts every enabled workflow matching a trigger; best-effort, callers fire it after their write succeeds.
func Dispatch(ctx context.Context, workspaceID uuid.UUID, triggerType string, payload model.WorkflowTriggerConfig, idempotencyKey string) {
	dispatch(ctx, workspaceID, triggerType, sourceFromTrigger(triggerType, payload), payload, idempotencyKey, 0)
}

// sourceFromTrigger links the run to the trigger payload's object; canonical payload means sites never pass the source.
func sourceFromTrigger(triggerType string, payload model.WorkflowTriggerConfig) Source {
	key := map[string]string{
		TriggerFormResponse:   "response_id",
		TriggerTask:           "task_id",
		TriggerCalendarEvent:  "event_id",
		TriggerInviteAccepted: "invite_id",
		TriggerUserJoined:     "user_id",
		TriggerManual:         "triggered_by",
	}[triggerType]
	if key == "" {
		return Source{}
	}
	return Source{Type: triggerType, ID: toString(payload[key])}
}

func dispatch(ctx context.Context, workspaceID uuid.UUID, triggerType string, source Source, payload model.WorkflowTriggerConfig, idempotencyKey string, depth int32) {
	// loop protection: automation-created objects re-emit no triggers, and anything that chains stops after maxDepth hops
	if depth > maxDepth {
		logWarning("workflow_loop_guard", "", workspaceID, repository.WorkflowObjectType, repository.LogData{
			"trigger": triggerType, "depth": depth,
		})
		return
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return
	}
	queries := repository.New(pgConn)

	workflows, err := queries.ListEnabledWorkflowsByTrigger(ctx, repository.ListEnabledWorkflowsByTriggerParams{
		WorkspaceID: workspaceID,
		TriggerType: triggerType,
	})
	if err != nil {
		return
	}
	for _, wf := range workflows {
		if !triggerMatches(wf, payload) {
			continue
		}
		run, err := startRun(ctx, queries, wf, triggerType, source, payload, idempotencyKey, depth)
		if err != nil || run == nil {
			continue
		}
		if err := executeOrEnqueue(*run, queries, wf); err != nil {
			logWarning("workflow_enqueue_failed", "", wf.WorkspaceID, repository.WorkflowObjectType, repository.LogData{"error": err.Error(), "run_id": run.ID.String()})
		}
	}
}

func inlineSemaphore() chan struct{} {
	inlineSlotsOnce.Do(func() {
		size := env.Env.WorkflowWorkerConcurrency
		if size < 1 {
			size = 5
		}
		inlineSlots = make(chan struct{}, size)
	})
	return inlineSlots
}

// executeOrEnqueue queues or runs inline; a failed enqueue stays queued for the reconciler; slots cap goroutines.
func executeOrEnqueue(run repository.WorkflowRun, queries *repository.Queries, wf repository.Workflow) error {
	if jobQueue != nil {
		return enqueueRun(run)
	}
	go func() {
		slots := inlineSemaphore()
		slots <- struct{}{}
		defer func() { <-slots }()
		safeExecuteRun(queries, wf, run)
	}()
	return nil
}

// safeExecuteRun is ExecuteRun with a recover: inline runs share the API process, so a panic cannot take it down.
func safeExecuteRun(queries *repository.Queries, wf repository.Workflow, run repository.WorkflowRun) {
	defer func() {
		if recovered := recover(); recovered != nil {
			logError("workflow_run_panic", "", run.WorkspaceID, repository.WorkflowObjectType, repository.LogData{
				"error":  fmt.Sprint(recovered),
				"run_id": run.ID.String(),
			})
		}
	}()
	ExecuteRun(context.Background(), queries, wf, run)
}

// triggerMatches applies the workflow's trigger config (a form id, a task event kind) to the payload.
func triggerMatches(wf repository.Workflow, payload map[string]interface{}) bool {
	switch wf.TriggerType {
	case TriggerFormResponse, TriggerTask, TriggerCalendarEvent:
		wanted := configString(wf.TriggerConfig, "event")
		if wanted != "" && wanted != "any" && wanted != toString(payload["event"]) {
			return false
		}
		if wf.TriggerType == TriggerFormResponse {
			if formID := configString(wf.TriggerConfig, "form_id"); formID != "" && formID != toString(payload["form_id"]) {
				return false
			}
		}
	}
	return true
}

// startRun enforces the per-workflow rate limit and idempotency, recording the run; a duplicate trigger returns nil.
func startRun(ctx context.Context, queries *repository.Queries, wf repository.Workflow, triggerType string, source Source, payload model.WorkflowTriggerConfig, idempotencyKey string, depth int32) (*repository.WorkflowRun, error) {
	recent, err := queries.CountWorkflowRunsSince(ctx, repository.CountWorkflowRunsSinceParams{
		WorkflowID: wf.ID,
		CreatedAt:  pgtype.Timestamptz{Time: now().Add(-time.Minute), Valid: true},
	})
	if err != nil {
		return nil, err
	}
	if recent >= maxRunsPerMinute {
		logWarning("workflow_rate_limited", "", wf.WorkspaceID, repository.WorkflowObjectType, repository.LogData{"workflow_id": wf.ID.String()})
		return nil, nil
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return nil, err
	}
	var key *string
	if idempotencyKey != "" {
		k := idempotencyKey
		key = &k
	}
	sourceType, sourceID := sourceParams(source)
	runs, err := queries.CreateWorkflowRun(ctx, repository.CreateWorkflowRunParams{
		ID:              id,
		WorkflowID:      wf.ID,
		WorkspaceID:     wf.WorkspaceID,
		Status:          RunStatusQueued,
		TriggerType:     triggerType,
		TriggerPayload:  payload,
		IdempotencyKey:  key,
		ActionsSnapshot: wf.Actions,
		GraphSnapshot:   wf.Graph,
		Depth:           depth,
		SourceType:      sourceType,
		SourceID:        sourceID,
	})
	if err != nil {
		return nil, err
	}
	if len(runs) == 0 {
		return nil, nil // duplicate trigger
	}
	_ = queries.RecordWorkflowRun(ctx, repository.RecordWorkflowRunParams{ID: wf.ID, WorkspaceID: wf.WorkspaceID})
	return &runs[0], nil
}

func sourceParams(source Source) (*string, *string) {
	if source.Type == "" || source.ID == "" {
		return nil, nil
	}
	return &source.Type, &source.ID
}

func RunNow(ctx context.Context, queries *repository.Queries, wf repository.Workflow, actorID uuid.UUID) (*repository.WorkflowRun, error) {
	run, err := startRun(ctx, queries, wf, TriggerManual, Source{Type: "user", ID: actorID.String()}, model.WorkflowTriggerConfig{
		"triggered_by": actorID.String(),
	}, "", 0)
	if err != nil || run == nil {
		return run, err
	}
	if err := executeOrEnqueue(*run, queries, wf); err != nil {
		logWarning("workflow_enqueue_failed", "", wf.WorkspaceID, repository.WorkflowObjectType, repository.LogData{"error": err.Error(), "run_id": run.ID.String()})
	}
	return run, nil
}

func RetryRun(ctx context.Context, queries *repository.Queries, wf repository.Workflow, original repository.WorkflowRun) (*repository.WorkflowRun, error) {
	id, err := shared.GenerateUuidV7()
	if err != nil {
		return nil, err
	}
	runs, err := queries.CreateWorkflowRun(ctx, repository.CreateWorkflowRunParams{
		ID:              id,
		WorkflowID:      wf.ID,
		WorkspaceID:     wf.WorkspaceID,
		Status:          RunStatusQueued,
		TriggerType:     original.TriggerType,
		TriggerPayload:  original.TriggerPayload,
		ActionsSnapshot: original.ActionsSnapshot,
		GraphSnapshot:   original.GraphSnapshot,
		Depth:           original.Depth,
		RetryOf:         pgtype.UUID{Bytes: original.ID, Valid: true},
		SourceType:      original.SourceType,
		SourceID:        original.SourceID,
	})
	if err != nil || len(runs) == 0 {
		return nil, err
	}
	_ = queries.RecordWorkflowRun(ctx, repository.RecordWorkflowRunParams{ID: wf.ID, WorkspaceID: wf.WorkspaceID})
	if err := executeOrEnqueue(runs[0], queries, wf); err != nil {
		logWarning("workflow_enqueue_failed", "", wf.WorkspaceID, repository.WorkflowObjectType, repository.LogData{"error": err.Error(), "run_id": runs[0].ID.String()})
	}
	return &runs[0], nil
}
