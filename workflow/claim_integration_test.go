package workflow

// The claim is what makes SQS's at-least-once delivery safe: of many workers
// holding the same message only one may execute the run. These tests run
// against a throwaway Postgres when TEST_POSTGRES_URI is set.

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m))
}

func createQueuedRun(t *testing.T, env *harness.Env, status string) repository.WorkflowRun {
	t.Helper()
	ctx := context.Background()
	newID := func() uuid.UUID {
		id, err := uuid.NewV7()
		if err != nil {
			t.Fatalf("uuid: %v", err)
		}
		return id
	}
	wf, err := env.Queries.CreateWorkflow(ctx, repository.CreateWorkflowParams{
		ID:            newID(),
		WorkspaceID:   env.Workspace.ID,
		Name:          "claim test",
		TriggerType:   TriggerManual,
		TriggerConfig: repository.WorkflowTriggerConfig{},
		Conditions:    repository.WorkflowConditionSet{Match: "all"},
		Actions:       repository.WorkflowActionList{},
		CreatedByID:   env.User.ID,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	runs, err := env.Queries.CreateWorkflowRun(ctx, repository.CreateWorkflowRunParams{
		ID:              newID(),
		WorkflowID:      wf.ID,
		WorkspaceID:     env.Workspace.ID,
		Status:          status,
		TriggerType:     TriggerManual,
		TriggerPayload:  repository.WorkflowTriggerConfig{"triggered_by": env.User.ID.String()},
		ActionsSnapshot: repository.WorkflowActionList{},
	})
	if err != nil || len(runs) != 1 {
		t.Fatalf("create run: %v", err)
	}
	return runs[0]
}

func TestClaimWorkflowRunIsExclusive(t *testing.T) {
	env := harness.Require(t)
	run := createQueuedRun(t, env, RunStatusQueued)
	ctx := context.Background()
	params := repository.ClaimWorkflowRunParams{ID: run.ID, WorkspaceID: run.WorkspaceID}

	var wins atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			claimed, err := env.Queries.ClaimWorkflowRun(ctx, params)
			if err == nil {
				if claimed.ID != run.ID || claimed.Status != RunStatusRunning {
					t.Errorf("claimed the wrong row: %+v", claimed)
				}
				wins.Add(1)
				return
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("unexpected claim error: %v", err)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("run was claimed %d times, want exactly 1", wins.Load())
	}
}

func TestClaimWaitingRunOnlyAfterResumeTime(t *testing.T) {
	env := harness.Require(t)
	run := createQueuedRun(t, env, RunStatusWaiting)
	ctx := context.Background()
	params := repository.ClaimWorkflowRunParams{ID: run.ID, WorkspaceID: run.WorkspaceID}

	if _, err := env.Pool.Exec(ctx, "update workflow_runs set resume_at = now() + interval '1 hour' where id = $1", run.ID); err != nil {
		t.Fatalf("set resume_at: %v", err)
	}
	if _, err := env.Queries.ClaimWorkflowRun(ctx, params); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("a waiting run was claimed before its resume time: %v", err)
	}

	if _, err := env.Pool.Exec(ctx, "update workflow_runs set resume_at = now() - interval '1 minute' where id = $1", run.ID); err != nil {
		t.Fatalf("set resume_at: %v", err)
	}
	claimed, err := env.Queries.ClaimWorkflowRun(ctx, params)
	if err != nil {
		t.Fatalf("due waiting run was not claimed: %v", err)
	}
	if claimed.Status != RunStatusRunning {
		t.Fatalf("claimed run has status %q", claimed.Status)
	}
}
