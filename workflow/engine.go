package workflow

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"bizMate/repository"
	notificationservice "bizMate/services/notifications"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Seams kept as vars so unit tests can run without a database, the network or
// the log pub/sub.
var (
	logInfo    = utils.LogInfo
	logWarning = utils.LogWarning
	logError   = utils.LogError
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

// retry runs fn with exponential backoff until it succeeds, the attempts run
// out, or the context is canceled.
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

// StartWorker resumes delayed runs and fires schedule triggers. Started once
// from main next to the other workers.
func StartWorker() {
	go func() {
		ticker := time.NewTicker(workflowWorkerInterval)
		defer ticker.Stop()
		for range ticker.C {
			pgConn, err := utils.GetPostgresDB()
			if err != nil {
				continue
			}
			queries := repository.New(pgConn)
			ctx := context.Background()
			ResumeWaitingRuns(ctx, queries)
			RunScheduledWorkflows(ctx, queries)
		}
	}()
}

// Dispatch starts every enabled workflow matching a trigger. It is
// best-effort: callers fire it in a goroutine after their write succeeded.
func Dispatch(ctx context.Context, workspaceID uuid.UUID, triggerType string, payload repository.WorkflowTriggerConfig, idempotencyKey string) {
	dispatch(ctx, workspaceID, triggerType, sourceFromTrigger(triggerType, payload), payload, idempotencyKey, 0)
}

// sourceFromTrigger links the run to the object in the trigger payload. The
// payload is the canonical event data, so every dispatch site gets this without
// passing the source again.
func sourceFromTrigger(triggerType string, payload repository.WorkflowTriggerConfig) Source {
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

func dispatch(ctx context.Context, workspaceID uuid.UUID, triggerType string, source Source, payload repository.WorkflowTriggerConfig, idempotencyKey string, depth int32) {
	// loop protection: automation-created objects do not re-emit triggers, and
	// anything that does chain is cut off after maxDepth hops
	if depth > maxDepth {
		logWarning("workflow_loop_guard", "", workspaceID, repository.WorkflowObjectType, repository.LogData{
			"trigger": triggerType, "depth": depth,
		})
		return
	}
	pgConn, err := utils.GetPostgresDB()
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

// executeOrEnqueue hands the run to the queue when one is configured, otherwise
// executes it in this process. A run that could not be enqueued stays queued and
// is re-sent by the reconciler, so it is never executed inline as a fallback.
// inlineSlots caps the goroutines of inline execution to the same concurrency
// the queue worker uses; a burst of triggers must not spawn runs without limit.
var (
	inlineSlots     chan struct{}
	inlineSlotsOnce sync.Once
)

func inlineSemaphore() chan struct{} {
	inlineSlotsOnce.Do(func() {
		size := utils.Env.WorkflowWorkerConcurrency
		if size < 1 {
			size = 5
		}
		inlineSlots = make(chan struct{}, size)
	})
	return inlineSlots
}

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

// safeExecuteRun is ExecuteRun with a recover: inline execution shares the API
// process, and a panic in one run must not take every request down.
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

// triggerMatches applies the workflow's trigger config (a form id, a task
// event kind) to the payload.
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

// startRun enforces the per-workflow rate limit and idempotency, records the
// run and returns it. A duplicate trigger returns nil.
func startRun(ctx context.Context, queries *repository.Queries, wf repository.Workflow, triggerType string, source Source, payload repository.WorkflowTriggerConfig, idempotencyKey string, depth int32) (*repository.WorkflowRun, error) {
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

	id, err := utils.GenerateUuidV7()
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

// sourceParams turns an optional source into the nullable columns of a run.
func sourceParams(source Source) (*string, *string) {
	if source.Type == "" || source.ID == "" {
		return nil, nil
	}
	return &source.Type, &source.ID
}

// RunNow starts a workflow by hand and returns the queued run.
func RunNow(ctx context.Context, queries *repository.Queries, wf repository.Workflow, actorID uuid.UUID) (*repository.WorkflowRun, error) {
	run, err := startRun(ctx, queries, wf, TriggerManual, Source{Type: "user", ID: actorID.String()}, repository.WorkflowTriggerConfig{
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

// RetryRun re-runs a finished run from the start with the same payload and
// action snapshot, keeping a link to the original.
func RetryRun(ctx context.Context, queries *repository.Queries, wf repository.Workflow, original repository.WorkflowRun) (*repository.WorkflowRun, error) {
	id, err := utils.GenerateUuidV7()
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

// ResumeWaitingRuns continues delayed runs whose resume time has passed.
func ResumeWaitingRuns(ctx context.Context, queries *repository.Queries) {
	runs, err := queries.ListDueWorkflowRuns(ctx)
	if err != nil {
		return
	}
	for _, run := range runs {
		if jobQueue != nil {
			// claim accepts a waiting run only once resume_at has passed
			_ = enqueueRun(run)
			continue
		}
		// claim first: every API instance lists the same due runs, and only the
		// claim decides which one executes it
		claimed, err := queries.ClaimWorkflowRun(ctx, repository.ClaimWorkflowRunParams{ID: run.ID, WorkspaceID: run.WorkspaceID})
		if err != nil {
			continue
		}
		wf, err := queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: claimed.WorkflowID, WorkspaceID: claimed.WorkspaceID})
		if err != nil {
			continue
		}
		// off the ticker goroutine: one slow run must not stop scheduling for
		// the whole process, and the claim already guarantees single execution
		go func(claimed repository.WorkflowRun, wf repository.Workflow) {
			slots := inlineSemaphore()
			slots <- struct{}{}
			defer func() { <-slots }()
			safeExecuteRun(queries, wf, claimed)
		}(claimed, wf)
	}
}

// RunScheduledWorkflows fires schedule triggers that are due. The
// idempotency key identifies the slot, so two ticks in one slot run once.
func RunScheduledWorkflows(ctx context.Context, queries *repository.Queries) {
	workflows, err := queries.ListEnabledScheduledWorkflows(ctx)
	if err != nil {
		return
	}
	for _, wf := range workflows {
		key, due := scheduleSlot(wf, now())
		if !due {
			continue
		}
		payload := repository.WorkflowTriggerConfig{"scheduled_at": now().UTC().Format(time.RFC3339)}
		run, err := startRun(ctx, queries, wf, TriggerSchedule, Source{}, payload, key, 0)
		if err != nil || run == nil {
			continue
		}
		if err := executeOrEnqueue(*run, queries, wf); err != nil {
			logWarning("workflow_enqueue_failed", "", wf.WorkspaceID, repository.WorkflowObjectType, repository.LogData{"error": err.Error(), "run_id": run.ID.String()})
		}
	}
}

// scheduleSlot decides whether a scheduled workflow is due now and returns the
// idempotency key of the slot it belongs to. Interval mode keeps the old
// "every N minutes" behavior; daily/weekly run at a wall-clock time in a
// timezone, at most once per slot.
func scheduleSlot(wf repository.Workflow, current time.Time) (string, bool) {
	location := time.UTC
	if tz := configString(wf.TriggerConfig, "timezone"); tz != "" {
		if loaded, err := time.LoadLocation(tz); err == nil {
			location = loaded
		}
	}

	// a slot before the workflow existed must not fire
	lastRun := wf.CreatedAt.Time
	if wf.LastRunAt.Valid && wf.LastRunAt.Time.After(lastRun) {
		lastRun = wf.LastRunAt.Time
	}

	mode := configString(wf.TriggerConfig, "mode")
	if mode == "daily" || mode == "weekly" {
		slot := latestScheduleSlot(mode, wf.TriggerConfig, current.In(location))
		if !slot.After(lastRun) {
			return "", false
		}
		return "schedule:" + slot.UTC().Format(time.RFC3339), true
	}

	interval := configInt(wf.TriggerConfig, "interval_minutes", 60)
	if interval < 5 {
		interval = 5
	}
	if wf.LastRunAt.Valid && wf.LastRunAt.Time.Add(time.Duration(interval)*time.Minute).After(current) {
		return "", false
	}
	return fmt.Sprintf("schedule:%d", current.Unix()/int64(interval*60)), true
}

// latestScheduleSlot is the most recent daily/weekly occurrence at or before now.
func latestScheduleSlot(mode string, config map[string]interface{}, localNow time.Time) time.Time {
	hour, minute := 9, 0
	if raw := configString(config, "time"); raw != "" {
		if parsed, err := time.Parse("15:04", raw); err == nil {
			hour, minute = parsed.Hour(), parsed.Minute()
		}
	}

	slot := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), hour, minute, 0, 0, localNow.Location())
	if mode == "weekly" {
		weekday := configInt(config, "weekday", 1)
		if weekday < 1 || weekday > 7 {
			weekday = 1
		}
		target := time.Weekday(weekday % 7) // ISO: 1=Monday ... 7=Sunday(0)
		diff := int(slot.Weekday()) - int(target)
		if diff < 0 {
			diff += 7
		}
		slot = slot.AddDate(0, 0, -diff)
	}
	if slot.After(localNow) {
		if mode == "weekly" {
			slot = slot.AddDate(0, 0, -7)
		} else {
			slot = slot.AddDate(0, 0, -1)
		}
	}
	return slot
}

// runContext carries one run while its actions execute.
type runContext struct {
	ctx      context.Context
	queries  *repository.Queries
	workflow repository.Workflow
	run      repository.WorkflowRun
	payload  map[string]interface{}
	actions  repository.WorkflowActionList
	log      repository.WorkflowActionLogList
	index    int32
	// nodeID is set when one graph node executes; it names the command instead
	// of the action index.
	nodeID string
	held   repository.RolePermissions
}

// ExecuteRun evaluates conditions and executes the remaining actions of a
// run. It is safe to call again for a waiting run: it resumes at the stored
// action index.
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
	held, err := permissionservice.GetUserPermissions(ctx, wf.CreatedByID, wf.WorkspaceID)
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
		entry := repository.WorkflowActionLog{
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
				// the run state is no longer durable: stop here instead of doing
				// more side effects that a redelivery would replay from the last
				// stored index
				return
			}
			emitChainedTrigger(r.ctx, r.workflow, r.run, action, output)
		}
	}
	r.succeed()
}

// splice replaces the branch action at the current index with the taken
// branch's actions and stores the expanded list, so a delay inside the branch
// resumes correctly.
func (r *runContext) splice(nested repository.WorkflowActionList) {
	next := make(repository.WorkflowActionList, 0, len(r.actions)-1+len(nested))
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

// retryLater parks a run that hit a transient action error and returns true.
// The scheduler resumes it at the next tick after the backoff, keeping the
// failed action at next_action_index so nothing before it replays.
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

// isRetryableAction separates transient failures from errors a retry cannot
// fix (validation, permissions, unknown role).
func isRetryableAction(actionType string, err error) bool {
	if actionType == ActionWebhook {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded)
}

func retryBackoff(attempt int32) time.Duration {
	return time.Duration(1<<(attempt-1)) * time.Minute
}

func persistRun(ctx context.Context, queries *repository.Queries, run repository.WorkflowRun, status string, actionLog repository.WorkflowActionLogList, index int32, resumeAt pgtype.Timestamptz, errMsg *string, finished bool) error {
	if actionLog == nil {
		actionLog = repository.WorkflowActionLogList{}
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

// recordRunOutcome tracks consecutive failures per workflow and alerts only at
// thresholds, instead of one notification per failed run. The run is marked
// first so a duplicate finalization cannot count twice.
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

// perform executes one non-flow action and returns its evidence.
func (r *runContext) perform(action repository.WorkflowAction) (map[string]interface{}, error) {
	switch action.Type {
	case ActionNotify:
		return r.notify(action.Config)
	case ActionCreateTask:
		return r.createTask(action.Config)
	case ActionCreateEvent:
		return r.createEvent(action.Config)
	case ActionAssignRole:
		return r.assignRole(action.Config)
	case ActionAssignPermission:
		return r.assignPermission(action.Config)
	case ActionWebhook:
		return r.sendWebhook(action.Config)
	}
	return nil, fmt.Errorf("unknown action %q", action.Type)
}

// require refuses an action the workflow builder could not perform themselves.
func (r *runContext) require(objectType repository.ObjectType, level repository.PermissionLevel) error {
	if hasPermissionLevel(r.held, objectType, level) {
		return nil
	}
	return fmt.Errorf("workflow owner does not have permission to %s %s", permissionLevelName(level), objectType)
}

func hasPermissionLevel(held repository.RolePermissions, objectType repository.ObjectType, level repository.PermissionLevel) bool {
	for _, permission := range held {
		if permission.ObjectID != uuid.Nil {
			continue
		}
		if permission.ObjectType == repository.WorkspaceObjectType && permission.Level&repository.PermissionLevelAdmin != 0 {
			return true
		}
		if permission.ObjectType == objectType && permission.Level&level != 0 {
			return true
		}
	}
	return false
}

func permissionLevelName(level repository.PermissionLevel) string {
	switch level {
	case repository.PermissionLevelRead:
		return "read"
	case repository.PermissionLevelCreate:
		return "create"
	case repository.PermissionLevelUpdate:
		return "update"
	case repository.PermissionLevelDelete:
		return "delete"
	case repository.PermissionLevelExport:
		return "export"
	case repository.PermissionLevelAdmin:
		return "admin"
	}
	return "access"
}

func (r *runContext) notify(config map[string]interface{}) (map[string]interface{}, error) {
	recipients := []uuid.UUID{}
	for _, raw := range configStrings(config, "user_ids") {
		if id, err := uuid.Parse(raw); err == nil {
			recipients = append(recipients, id)
		}
	}
	if len(recipients) == 0 {
		recipients = append(recipients, r.workflow.CreatedByID)
	}

	title := RenderTemplate(configString(config, "title"), r.payload)
	if strings.TrimSpace(title) == "" {
		title = r.workflow.Name
	}
	body := RenderTemplate(configString(config, "body"), r.payload)
	link := RenderTemplate(configString(config, "link"), r.payload)
	if link == "" {
		link = fmt.Sprintf("/app/%s/workflows", r.workflow.WorkspaceID)
	}

	notificationservice.NotifyWorkflowAction(r.ctx, r.queries, r.workflow.WorkspaceID, recipients, title, body, link, r.workflow.ID)
	return map[string]interface{}{"notified": len(recipients)}, nil
}

func (r *runContext) createTask(config map[string]interface{}) (map[string]interface{}, error) {
	if err := r.require(repository.TaskObjectType, repository.PermissionLevelCreate); err != nil {
		return nil, err
	}

	title := RenderTemplate(configString(config, "title"), r.payload)
	if strings.TrimSpace(title) == "" {
		return nil, errors.New("task title is required")
	}
	status := configString(config, "status")
	if status == "" {
		status = "todo"
	}
	switch status {
	case "todo", "in_progress", "done", "canceled":
	default:
		return nil, fmt.Errorf("invalid task status %q", status)
	}
	priority := int16(configInt(config, "priority", 0))
	if priority < 0 {
		priority = 0
	}
	if priority > 4 {
		priority = 4
	}

	var dueDate pgtype.Timestamptz
	if days := configInt(config, "due_in_days", 0); days > 0 {
		dueDate = pgtype.Timestamptz{Time: now().AddDate(0, 0, days), Valid: true}
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return nil, err
	}
	sourceID := r.workflow.ID.String()
	created, err := r.queries.CreateTask(r.ctx, repository.CreateTaskParams{
		ID:          id,
		WorkspaceID: r.workflow.WorkspaceID,
		ProjectID:   parsePgUUID(configString(config, "project_id")),
		Title:       title,
		Description: RenderTemplate(configString(config, "description"), r.payload),
		Status:      status,
		Priority:    priority,
		DueDate:     dueDate,
		SourceType:  "workflow",
		SourceID:    &sourceID,
		CreatedByID: r.workflow.CreatedByID,
	})
	if err != nil {
		return nil, err
	}

	assigned := []string{}
	for _, raw := range configStrings(config, "assignee_ids") {
		userID, err := uuid.Parse(raw)
		if err != nil {
			continue
		}
		member, err := r.queries.IsUserWorkspaceMember(r.ctx, repository.IsUserWorkspaceMemberParams{UserID: userID, WorkspaceID: r.workflow.WorkspaceID})
		if err != nil || !member {
			continue
		}
		rows, err := r.queries.AddTaskAssignee(r.ctx, repository.AddTaskAssigneeParams{
			TaskID: created.ID, UserID: userID, WorkspaceID: r.workflow.WorkspaceID,
		})
		if err == nil && rows > 0 {
			assigned = append(assigned, userID.String())
		}
	}
	return map[string]interface{}{"task_id": created.ID.String(), "title": created.Title, "assignees": assigned}, nil
}

func (r *runContext) createEvent(config map[string]interface{}) (map[string]interface{}, error) {
	if err := r.require(repository.CalendarEventObjectType, repository.PermissionLevelCreate); err != nil {
		return nil, err
	}

	name := RenderTemplate(configString(config, "name"), r.payload)
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("event name is required")
	}
	startRaw := strings.TrimSpace(RenderTemplate(configString(config, "start_time"), r.payload))
	if startRaw == "" {
		return nil, errors.New("event start time is required")
	}
	start, err := parseEventStart(startRaw, eventLocation(config))
	if err != nil {
		return nil, fmt.Errorf("could not understand event start time %q: %w", startRaw, err)
	}
	duration := configInt(config, "duration_minutes", 30)
	if duration < 5 {
		duration = 5
	}
	end := start.Add(time.Duration(duration) * time.Minute)

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return nil, err
	}
	description := RenderTemplate(configString(config, "description"), r.payload)
	isPrivate := false
	if err := r.queries.CreateCalendarEvent(r.ctx, repository.CreateCalendarEventParams{
		WorkspaceID:     r.workflow.WorkspaceID,
		ID:              id,
		Name:            name,
		Description:     &description,
		StartTime:       pgtype.Timestamptz{Time: start, Valid: true},
		EndTime:         pgtype.Timestamptz{Time: end, Valid: true},
		IsPrivate:       &isPrivate,
		CreatedByID:     r.workflow.CreatedByID,
		IsAllDay:        false,
		ReminderMinutes: 0,
	}); err != nil {
		return nil, err
	}

	for _, raw := range configStrings(config, "attendee_ids") {
		userID, err := uuid.Parse(raw)
		if err != nil {
			continue
		}
		member, err := r.queries.IsUserWorkspaceMember(r.ctx, repository.IsUserWorkspaceMemberParams{UserID: userID, WorkspaceID: r.workflow.WorkspaceID})
		if err != nil || !member {
			continue
		}
		_ = r.queries.AddCalendarEventParticipant(r.ctx, repository.AddCalendarEventParticipantParams{
			UserID: userID, EventID: id,
		})
	}
	return map[string]interface{}{"event_id": id.String(), "name": name, "start_time": start.Format(time.RFC3339)}, nil
}

// eventLocation is the zone for start times that carry no offset, mirroring the
// schedule trigger's timezone config. Bad names fall back to UTC; validation
// rejects them at save time.
func eventLocation(config map[string]interface{}) *time.Location {
	if tz := configString(config, "timezone"); tz != "" {
		if location, err := time.LoadLocation(tz); err == nil {
			return location
		}
	}
	return time.UTC
}

// parseEventStart accepts what triggers usually carry: an RFC3339 timestamp, a
// naive date and time, or a bare date, which books at 09:00. Naive values are
// wall-clock in location.
func parseEventStart(raw string, location *time.Location) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return parsed, nil
	}
	for _, layout := range []string{
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	} {
		if parsed, err := time.ParseInLocation(layout, raw, location); err == nil {
			return parsed, nil
		}
	}
	if parsed, err := time.ParseInLocation("2006-01-02", raw, location); err == nil {
		return time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 9, 0, 0, 0, location), nil
	}
	return time.Time{}, errors.New("expected a date like 2006-01-02, a time like 2006-01-02 15:04, or a timestamp with an offset")
}

func (r *runContext) assignRole(config map[string]interface{}) (map[string]interface{}, error) {
	userID, err := uuid.Parse(configString(config, "user_id"))
	if err != nil {
		return nil, errors.New("assign_role needs a valid user_id")
	}

	var role repository.Role
	if roleName := configString(config, "role_name"); roleName != "" {
		role, err = r.queries.GetRoleByName(r.ctx, repository.GetRoleByNameParams{WorkspaceID: r.workflow.WorkspaceID, Name: roleName})
		if err != nil {
			return nil, fmt.Errorf("unknown role")
		}
	} else {
		roleID, parseErr := uuid.Parse(configString(config, "role_id"))
		if parseErr != nil {
			return nil, errors.New("assign_role needs a valid role_id or role_name")
		}
		role, err = r.queries.GetRoleById(r.ctx, repository.GetRoleByIdParams{ID: roleID, WorkspaceID: r.workflow.WorkspaceID})
		if err != nil {
			return nil, fmt.Errorf("unknown role")
		}
	}

	if !permissionservice.CanGrantPermissions(r.held, role.Permissions) {
		return nil, errors.New("workflow owner cannot grant this role")
	}
	rows, err := r.queries.AddUserToRole(r.ctx, repository.AddUserToRoleParams{
		RoleID: role.ID, UserID: userID, WorkspaceID: r.workflow.WorkspaceID,
	})
	if err != nil {
		return nil, err
	}
	if rows == 0 {
		return nil, errors.New("user and role must belong to this workspace")
	}
	return map[string]interface{}{"user_id": userID.String(), "role_id": role.ID.String()}, nil
}

func (r *runContext) assignPermission(config map[string]interface{}) (map[string]interface{}, error) {
	userID, err := uuid.Parse(configString(config, "user_id"))
	if err != nil {
		return nil, errors.New("assign_permission needs a valid user_id")
	}
	objectType := repository.ObjectType(configString(config, "object_type"))
	if objectType == "" {
		return nil, errors.New("assign_permission needs an object_type")
	}
	level := repository.PermissionLevel(configInt(config, "level", 0))
	if level <= 0 || level&^repository.PermissionLevelAll != 0 {
		return nil, errors.New("invalid permission level")
	}
	requested := repository.RolePermissions{{ObjectType: objectType, Level: level}}
	if !permissionservice.CanGrantPermissions(r.held, requested) {
		return nil, errors.New("workflow owner cannot grant this permission")
	}
	member, err := r.queries.IsUserWorkspaceMember(r.ctx, repository.IsUserWorkspaceMemberParams{
		UserID: userID, WorkspaceID: r.workflow.WorkspaceID,
	})
	if err != nil {
		return nil, err
	}
	if !member {
		return nil, errors.New("user is not a member of this workspace")
	}
	id, err := utils.GenerateUuidV7()
	if err != nil {
		return nil, err
	}
	if err := r.queries.AddBarePermissionToUser(r.ctx, repository.AddBarePermissionToUserParams{
		ID:          id,
		UserID:      userID,
		WorkspaceID: r.workflow.WorkspaceID,
		ObjectType:  objectType,
		ObjectID:    uuid.Nil,
		Level:       level,
	}); err != nil {
		return nil, err
	}
	return map[string]interface{}{"user_id": userID.String(), "object_type": string(objectType), "level": int32(level)}, nil
}

func (r *runContext) sendWebhook(config map[string]interface{}) (map[string]interface{}, error) {
	rawURL := RenderTemplate(configString(config, "url"), r.payload)
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, errors.New("webhook url must be a valid http(s) url")
	}
	// literal private targets are refused here; hostnames are resolved and
	// checked in safeDialContext, which binds the connection to the resolved
	// public IP (no DNS-rebinding window)
	if isPrivateHost(parsed.Hostname()) {
		return nil, errors.New("webhook host is not allowed")
	}

	body, err := json.Marshal(map[string]interface{}{
		"workflow": map[string]interface{}{"id": r.workflow.ID, "name": r.workflow.Name},
		"run_id":   r.run.ID,
		"trigger":  r.payload,
		"action":   config,
	})
	if err != nil {
		return nil, err
	}

	// transient network errors and 5xx/429 retry with backoff; the idempotency
	// key lets receivers dedupe a repeated call
	var resp *http.Response
	err = retry(r.ctx, maxActionAttempts, func() error {
		req, err := http.NewRequestWithContext(r.ctx, http.MethodPost, rawURL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "BizMate-Workflow")
		req.Header.Set("X-BizMate-Workflow-ID", r.workflow.ID.String())
		req.Header.Set("X-BizMate-Idempotency-Key", r.run.ID.String()+":"+r.actionKey())

		attempt, err := httpClient.Do(req)
		if err != nil {
			return err
		}
		if attempt.StatusCode == 429 || attempt.StatusCode >= 500 {
			attempt.Body.Close()
			return fmt.Errorf("webhook returned status %d", attempt.StatusCode)
		}
		resp = attempt
		return nil
	})
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("webhook returned status %d", resp.StatusCode)
	}
	return map[string]interface{}{"status_code": resp.StatusCode}, nil
}

// actionKey identifies the action within its run for idempotency keys.
func (r *runContext) actionKey() string {
	if r.nodeID != "" {
		return r.nodeID
	}
	return fmt.Sprintf("%d", r.index)
}

// isPrivateHost rejects loopback, private, link-local and unspecified targets.
func isPrivateHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	return isPrivateAddress(ip)
}

func isPrivateAddress(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()
}

// safeDialContext resolves the target itself and connects only to a public
// address. Checking the hostname before dialing would leave a DNS-rebinding
// window; binding the connection to the resolved IP closes it.
func safeDialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if isPrivateHost(host) {
		return nil, errors.New("webhook host is not allowed")
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	var lastErr error
	for _, resolved := range addresses {
		if isPrivateAddress(resolved.IP) {
			continue
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(resolved.IP.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("webhook host is not allowed")
}

func parsePgUUID(raw string) pgtype.UUID {
	id, err := uuid.Parse(raw)
	if err != nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}
