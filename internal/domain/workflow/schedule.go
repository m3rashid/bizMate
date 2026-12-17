package workflow

import (
	"context"
	"fmt"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
)

// StartScheduler re-enqueues Postgres-resident work (due runs, schedules, lost messages); idempotency keeps it safe.
// One implementation for both process modes: the API inline mode and the queue worker.
func StartScheduler(ctx context.Context, queries *repository.Queries) {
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
		// claim first: every API instance lists the same due runs, and only the claim decides which one executes it
		claimed, err := queries.ClaimWorkflowRun(ctx, repository.ClaimWorkflowRunParams{ID: run.ID, WorkspaceID: run.WorkspaceID})
		if err != nil {
			continue
		}
		wf, err := queries.GetWorkflowById(ctx, repository.GetWorkflowByIdParams{ID: claimed.WorkflowID, WorkspaceID: claimed.WorkspaceID})
		if err != nil {
			continue
		}
		// off the ticker goroutine: one slow run must not stall scheduling, and the claim already guarantees single execution
		go func(claimed repository.WorkflowRun, wf repository.Workflow) {
			slots := inlineSemaphore()
			slots <- struct{}{}
			defer func() { <-slots }()
			safeExecuteRun(queries, wf, claimed)
		}(claimed, wf)
	}
}

// RunScheduledWorkflows fires due schedule triggers; idempotency key is the slot, so two ticks in one slot run once.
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
		payload := model.WorkflowTriggerConfig{"scheduled_at": now().UTC().Format(time.RFC3339)}
		run, err := startRun(ctx, queries, wf, TriggerSchedule, Source{}, payload, key, 0)
		if err != nil || run == nil {
			continue
		}
		if err := executeOrEnqueue(*run, queries, wf); err != nil {
			logWarning("workflow_enqueue_failed", "", wf.WorkspaceID, repository.WorkflowObjectType, repository.LogData{"error": err.Error(), "run_id": run.ID.String()})
		}
	}
}

// scheduleSlot returns the slot key when a scheduled workflow is due: interval, or daily/weekly at a wall-clock time.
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
