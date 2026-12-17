package agents

import (
	"context"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/jobs"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	// reconcileAfter is how long a queued run or approved action may sit before its queue message is assumed lost.
	reconcileAfter = 2 * time.Minute
	reconcileBatch = 50
)

// StartReconciler re-enqueues lost runs/actions and reaps dead work; actions are idempotent (execution claims first).
func StartReconciler(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				ReconcileOnce(ctx)
			}
		}
	}()
}

// ReconcileOnce is one reconciler pass, exported for tests.
func ReconcileOnce(ctx context.Context) {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return
	}
	queries := repository.New(pgConn)

	cutoff := pgtype.Timestamptz{Time: time.Now().Add(-reconcileAfter), Valid: true}
	if runs, err := queries.ListStaleQueuedAgentRuns(ctx, repository.ListStaleQueuedAgentRunsParams{UpdatedAt: cutoff, Limit: reconcileBatch}); err == nil {
		for _, runID := range runs {
			StartRun(ctx, queries, runID)
		}
	}
	if actions, err := queries.ListStaleApprovedAgentActions(ctx, repository.ListStaleApprovedAgentActionsParams{UpdatedAt: cutoff, Limit: reconcileBatch}); err == nil {
		for _, actionID := range actions {
			StartApprovalResume(ctx, queries, actionID)
		}
	}

	reapStale(ctx, queries)
}

// reapStale fails actions/runs idle long past the run timeout: their worker is gone, so nothing else will close them.
func reapStale(ctx context.Context, queries *repository.Queries) {
	timeout := env.Env.AgentRunTimeout
	if timeout <= 0 {
		timeout = runTimeout
	}
	cutoff := pgtype.Timestamptz{Time: time.Now().Add(-(timeout + 5*time.Minute)), Valid: true}

	if err := queries.FailStaleAgentActions(ctx, cutoff); err != nil {
		return
	}
	runs, err := queries.FailStaleAgentRuns(ctx, cutoff)
	if err != nil {
		return
	}
	store := RunStore{Queries: queries}
	for _, run := range runs {
		_, _ = store.AppendEvent(ctx, run.ID, "run.failed", map[string]string{"code": "run_timeout"})
		go jobs.LogInfo(repository.AgentEventRunFailed, "", run.WorkspaceID, repository.AgentObjectType, repository.LogData{
			"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "run_id": run.ID.String(), "error_code": "run_timeout",
		})
	}
}
