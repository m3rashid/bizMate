package workflow

// A workflow's action output re-enters the trigger pipeline as the next
// workflow's input (emitChainedTrigger). The e2e stack runs the engine without
// a command queue, where that path is not reached, so it is covered here.

import (
	"context"
	"testing"
	"time"

	"bizMate/infra/test/harness"
	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestChainedTriggerCarriesActionOutput(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	// dispatch executes runs inline only without a job queue
	previousQueue := jobQueue
	jobQueue = nil
	t.Cleanup(func() { jobQueue = previousQueue })

	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	title := "chained-" + id.String()
	target, err := env.Queries.CreateWorkflow(ctx, repository.CreateWorkflowParams{
		ID:          id,
		WorkspaceID: env.Workspace.ID,
		Name:        "chain target",
		Enabled:     true,
		TriggerType: TriggerTask,
		TriggerConfig: repository.WorkflowTriggerConfig{
			"event": "created",
		},
		Conditions: repository.WorkflowConditionSet{
			Match: "all",
			Groups: []repository.WorkflowConditionGroup{{
				Match: "all",
				Conditions: []repository.WorkflowCondition{
					{Field: "title", Operator: "equals", Value: title},
				},
			}},
		},
		Actions:     repository.WorkflowActionList{{Type: ActionNotify, Config: map[string]interface{}{"title": "chained"}}},
		CreatedByID: env.User.ID,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}

	taskID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	emitChainedTrigger(
		ctx,
		repository.Workflow{WorkspaceID: env.Workspace.ID},
		repository.WorkflowRun{Depth: 0},
		repository.WorkflowAction{Type: ActionCreateTask},
		map[string]interface{}{"task_id": taskID.String(), "title": title},
	)

	deadline := time.Now().Add(10 * time.Second)
	for {
		runs, err := env.Queries.ListWorkflowRuns(ctx, repository.ListWorkflowRunsParams{
			WorkspaceID: env.Workspace.ID,
			WorkflowID:  pgtype.UUID{Bytes: target.ID, Valid: true},
			PageLimit:   10,
		})
		if err != nil {
			t.Fatalf("list runs: %v", err)
		}
		if len(runs) > 0 && runs[0].Status == RunStatusSuccess {
			if got := toString(runs[0].TriggerPayload["task_id"]); got != taskID.String() {
				t.Fatalf("trigger payload task_id = %q, want %q", got, taskID)
			}
			if got := toString(runs[0].TriggerPayload["title"]); got != title {
				t.Fatalf("trigger payload title = %q, want %q", got, title)
			}
			return
		}
		if time.Now().After(deadline) {
			if len(runs) > 0 {
				t.Fatalf("chained run did not succeed: status %q error %v", runs[0].Status, runs[0].Error)
			}
			t.Fatal("no chained run after 10s")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
