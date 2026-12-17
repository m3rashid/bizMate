package workflow

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/platform/jobs"
	notificationservice "bizMate/internal/services/notifications"
	permissionservice "bizMate/internal/services/permissions"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Seams kept as vars so unit tests can run without a database, the network or the log pub/sub.
var (
	logInfo    = jobs.LogInfo
	logWarning = jobs.LogWarning
	logError   = jobs.LogError
	httpClient = &http.Client{
		Timeout:   maxWebhookTimeout * time.Second,
		Transport: &http.Transport{DialContext: safeDialContext},
	}
	now            = time.Now
	retryBaseDelay = time.Second
)

const (
	maxActionAttempts = 3
	runMaxLifetime    = 30 * 24 * time.Hour
)

func retry(ctx context.Context, attempts int, fn func() error) error {
	var err error
	delay := retryBaseDelay
	for attempt := 1; attempt <= attempts; attempt++ {
		if err = fn(); err == nil {
			return nil
		}
		if attempt == attempts {
			break
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
	}
	return err
}

const workflowWorkerInterval = 30 * time.Second

var (
	inlineSlots     chan struct{}
	inlineSlotsOnce sync.Once
)

type runContext struct {
	ctx      context.Context
	queries  *repository.Queries
	workflow repository.Workflow
	run      repository.WorkflowRun
	payload  map[string]interface{}
	actions  model.WorkflowActionList
	log      model.WorkflowActionLogList
	index    int32
	// nodeID is set when one graph node executes; it names the command instead of the action index.
	nodeID string
	held   repository.RolePermissions
}

// ExecuteRun evaluates conditions and runs remaining actions; safe to re-call for a waiting run, resuming at its index.
func ExecuteRun(ctx context.Context, queries *repository.Queries, wf repository.Workflow, run repository.WorkflowRun) {
	if !run.GraphSnapshot.IsEmpty() {
		if !applyGraphConditions(ctx, queries, wf, run) {
			return
		}
		executeGraphInline(ctx, queries, wf, run)
		return
	}
	if !run.StartedAt.Valid {
		run.StartedAt = pgtype.Timestamptz{Time: now(), Valid: true}
	}

	if run.ConditionsMatched == nil {
		matched := EvaluateConditions(wf.Conditions, run.TriggerPayload)
		run.ConditionsMatched = &matched
		if !matched {
			reason := "conditions not met"
			persistRun(ctx, queries, run, RunStatusSkipped, run.ActionLog, run.NextActionIndex, pgtype.Timestamptz{}, &reason, true)
			auditRun(ctx, queries, wf, run, RunStatusSkipped, reason)
			return
		}
	}

	// permission-scoped execution: the builder's current access is the ceiling
	member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
		UserID:      wf.CreatedByID,
		WorkspaceID: wf.WorkspaceID,
	})
	if err != nil || !member {
		msg := "workflow owner is no longer a member of this workspace"
		persistRun(ctx, queries, run, RunStatusFailed, run.ActionLog, run.NextActionIndex, pgtype.Timestamptz{}, &msg, true)
		auditRun(ctx, queries, wf, run, RunStatusFailed, msg)
		return
	}
	held, err := permissionservice.GetUserPermissions(ctx, queries, wf.CreatedByID, wf.WorkspaceID)
	if err != nil {
		msg := "could not load the workflow owner's permissions"
		persistRun(ctx, queries, run, RunStatusFailed, run.ActionLog, run.NextActionIndex, pgtype.Timestamptz{}, &msg, true)
		auditRun(ctx, queries, wf, run, RunStatusFailed, msg)
		return
	}

	runner := &runContext{
		ctx:      ctx,
		queries:  queries,
		workflow: wf,
		run:      run,
		payload:  run.TriggerPayload,
		actions:  run.ActionsSnapshot,
		log:      run.ActionLog,
		index:    run.NextActionIndex,
		held:     held,
	}
	// a resumed run rebuilds the steps context from the persisted action log
	for _, entry := range run.ActionLog {
		runner.payload = withStepResult(runner.payload, entry.Index, entry.Output)
	}
	runner.loop()
}

func (r *runContext) loop() {
	for int(r.index) < len(r.actions) {
		// cancel can arrive while the run executes; check before each action
		if progress, err := r.queries.GetWorkflowRunById(r.ctx, repository.GetWorkflowRunByIdParams{ID: r.run.ID, WorkspaceID: r.run.WorkspaceID}); err == nil && progress.CancelRequestedAt.Valid {
			r.cancel()
			return
		}
		action := r.actions[r.index]
		entry := model.WorkflowActionLog{
			Index:     len(r.log),
			Type:      action.Type,
			Input:     action.Config,
			StartedAt: now(),
		}

		switch action.Type {
		case ActionDelay:
			minutes := configInt(action.Config, "minutes", 0)
			entry.Status = "waiting"
			entry.FinishedAt = now()
			r.log = append(r.log, entry)
			r.index++
			resumeAt := now().Add(time.Duration(minutes) * time.Minute)
			r.persist(RunStatusWaiting, pgtype.Timestamptz{Time: resumeAt, Valid: true}, nil, false)
			return

		case ActionBranch:
			condition, err := configConditionSet(action.Config, "condition")
			if err != nil {
				entry.Status = "failed"
				entry.Error = err.Error()
				entry.FinishedAt = now()
				r.log = append(r.log, entry)
				r.fail(err)
				return
			}
			taken := "else"
			nested := configActions(action.Config, "else")
			if EvaluateConditions(condition, r.payload) {
				taken = "then"
				nested = configActions(action.Config, "then")
			}
			entry.Status = "success"
			entry.Output = map[string]interface{}{"taken": taken, "actions": len(nested)}
			entry.FinishedAt = now()
			r.log = append(r.log, entry)
			r.payload = withStepResult(r.payload, entry.Index, entry.Output)
			r.splice(nested)
			continue

		case ActionStop:
			entry.Status = "success"
			entry.FinishedAt = now()
			r.log = append(r.log, entry)
			r.succeed()
			return

		default:
			output, err := r.perform(action)
			entry.FinishedAt = now()
			if err != nil {
				entry.Status = "failed"
				entry.Error = err.Error()
				r.log = append(r.log, entry)
				if r.retryLater(action.Type, err) {
					return
				}
				r.fail(err)
				return
			}
			entry.Status = "success"
			entry.Output = output
			r.log = append(r.log, entry)
			r.payload = withStepResult(r.payload, entry.Index, entry.Output)
			r.index++
			r.run.RetryAttempt = 0
			if err := r.persist(RunStatusRunning, pgtype.Timestamptz{}, nil, false); err != nil {
				// state is no longer durable: stop instead of replaying more side effects from the last stored index on redelivery
				return
			}
			emitChainedTrigger(r.ctx, r.workflow, r.run, action, output)
		}
	}
	r.succeed()
}

// splice substitutes the taken branch's actions at the index and stores the list, so a delay inside the branch resumes.
func (r *runContext) splice(nested model.WorkflowActionList) {
	next := make(model.WorkflowActionList, 0, len(r.actions)-1+len(nested))
	next = append(next, r.actions[:r.index]...)
	next = append(next, nested...)
	next = append(next, r.actions[r.index+1:]...)
	r.actions = next
	_ = r.queries.UpdateWorkflowRunActions(r.ctx, repository.UpdateWorkflowRunActionsParams{
		ActionsSnapshot: r.actions,
		NextActionIndex: r.index,
		ID:              r.run.ID,
		WorkspaceID:     r.run.WorkspaceID,
	})
}

func (r *runContext) persist(status string, resumeAt pgtype.Timestamptz, errMsg *string, finished bool) error {
	return persistRun(r.ctx, r.queries, r.run, status, r.log, r.index, resumeAt, errMsg, finished)
}

func (r *runContext) succeed() {
	r.persist(RunStatusSuccess, pgtype.Timestamptz{}, nil, true)
	auditRun(r.ctx, r.queries, r.workflow, r.run, RunStatusSuccess, "")
}

func (r *runContext) fail(err error) {
	msg := err.Error()
	r.persist(RunStatusFailed, pgtype.Timestamptz{}, &msg, true)
	auditRun(r.ctx, r.queries, r.workflow, r.run, RunStatusFailed, msg)
}

func (r *runContext) cancel() {
	msg := "run was canceled"
	r.persist(RunStatusCanceled, pgtype.Timestamptz{}, &msg, true)
	auditRun(r.ctx, r.queries, r.workflow, r.run, RunStatusCanceled, msg)
}

// retryLater parks a run on a transient error; the scheduler resumes after backoff, failed action still at its index.
func (r *runContext) retryLater(actionType string, actionErr error) bool {
	if !isRetryableAction(actionType, actionErr) {
		return false
	}
	attempt := r.run.RetryAttempt + 1
	if attempt > maxActionAttempts {
		return false
	}
	r.run.RetryAttempt = attempt
	msg := actionErr.Error()
	r.persist(RunStatusWaiting, pgtype.Timestamptz{Time: now().Add(retryBackoff(attempt)), Valid: true}, &msg, false)
	logWarning("workflow_action_retry", "", r.workflow.WorkspaceID, repository.WorkflowObjectType, repository.LogData{
		"workflow_id": r.workflow.ID.String(), "run_id": r.run.ID.String(), "action": actionType, "attempt": attempt, "error": msg,
	})
	return true
}

// isRetryableAction separates transient failures from retry-proof errors (validation, permissions, unknown role).
func isRetryableAction(actionType string, err error) bool {
	if actionType == ActionWebhook {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded)
}

func retryBackoff(attempt int32) time.Duration {
	return time.Duration(1<<(attempt-1)) * time.Minute
}

func persistRun(ctx context.Context, queries *repository.Queries, run repository.WorkflowRun, status string, actionLog model.WorkflowActionLogList, index int32, resumeAt pgtype.Timestamptz, errMsg *string, finished bool) error {
	if actionLog == nil {
		actionLog = model.WorkflowActionLogList{}
	}
	var finishedAt pgtype.Timestamptz
	if finished {
		finishedAt = pgtype.Timestamptz{Time: now(), Valid: true}
	}
	err := queries.UpdateWorkflowRun(ctx, repository.UpdateWorkflowRunParams{
		Status:            status,
		ActionLog:         actionLog,
		NextActionIndex:   index,
		ConditionsMatched: run.ConditionsMatched,
		Error:             errMsg,
		StartedAt:         run.StartedAt,
		ResumeAt:          resumeAt,
		RetryAttempt:      run.RetryAttempt,
		FinishedAt:        finishedAt,
		ID:                run.ID,
		WorkspaceID:       run.WorkspaceID,
	})
	if finished {
		_ = queries.SetWorkflowLastRunStatus(ctx, repository.SetWorkflowLastRunStatusParams{
			LastRunStatus: &status,
			LastRunError:  errMsg,
			ID:            run.WorkflowID,
			WorkspaceID:   run.WorkspaceID,
		})
	}
	return err
}

func auditRun(ctx context.Context, queries *repository.Queries, wf repository.Workflow, run repository.WorkflowRun, status string, errMsg string) {
	data := repository.LogData{
		"workflow_id":   wf.ID.String(),
		"workflow_name": wf.Name,
		"run_id":        run.ID.String(),
		"status":        status,
	}
	if errMsg != "" {
		data["error"] = errMsg
	}
	go logInfo("workflow_run", "", wf.WorkspaceID, repository.WorkflowObjectType, data)

	recordRunOutcome(ctx, queries, wf, run.ID, status, errMsg)
}

// recordRunOutcome tracks consecutive failures and alerts at thresholds, not per run; each is marked before counting.
func recordRunOutcome(ctx context.Context, queries *repository.Queries, wf repository.Workflow, runID uuid.UUID, status string, errMsg string) {
	if _, err := queries.MarkWorkflowRunOutcomeRecorded(ctx, repository.MarkWorkflowRunOutcomeRecordedParams{ID: runID, WorkspaceID: wf.WorkspaceID}); err != nil {
		return
	}
	if status != RunStatusFailed && status != RunStatusSuccess {
		return
	}
	count, err := queries.RecordWorkflowRunOutcome(ctx, repository.RecordWorkflowRunOutcomeParams{
		Failed: status == RunStatusFailed, ID: wf.ID, WorkspaceID: wf.WorkspaceID,
	})
	if err != nil || status != RunStatusFailed {
		return
	}
	// first alert at 3, then every 5 failures
	if count < 3 || (count > 3 && count%5 != 0) {
		return
	}
	body := fmt.Sprintf("%d runs failed in a row.", count)
	if errMsg != "" {
		body = fmt.Sprintf("%d runs failed in a row. Last error: %s", count, errMsg)
	}
	notificationservice.NotifyWorkflowAction(ctx, queries, wf.WorkspaceID, []uuid.UUID{wf.CreatedByID},
		fmt.Sprintf("Workflow %q keeps failing", wf.Name), body,
		fmt.Sprintf("/app/%s/workflows", wf.WorkspaceID), wf.ID)
}
