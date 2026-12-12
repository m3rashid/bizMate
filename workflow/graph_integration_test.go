package workflow

// Graph execution against a real database: nodes run in dependency order, the
// steps context feeds later nodes, joins wait for their sources and the run
// status is derived from the node ledger.

import (
	"context"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/repository"

	"github.com/google/uuid"
)

func TestGraphRunExecutesInOrder(t *testing.T) {
	env := harness.Require(t)
	ctx := context.Background()
	newID := func() uuid.UUID {
		id, err := uuid.NewV7()
		if err != nil {
			t.Fatalf("uuid: %v", err)
		}
		return id
	}

	graph := repository.WorkflowGraph{
		Nodes: []repository.WorkflowNode{
			{ID: "notify", Type: ActionNotify, Config: map[string]interface{}{"title": "hello"}},
			{ID: "task", Type: ActionCreateTask, Config: map[string]interface{}{"title": "{{steps.notify.notified}} reminder"}},
		},
		Edges: []repository.WorkflowEdge{{From: "notify", To: "task"}},
	}

	wf, err := env.Queries.CreateWorkflow(ctx, repository.CreateWorkflowParams{
		ID:            newID(),
		WorkspaceID:   env.Workspace.ID,
		Name:          "graph run test",
		TriggerType:   TriggerManual,
		TriggerConfig: repository.WorkflowTriggerConfig{},
		Conditions:    repository.WorkflowConditionSet{Match: "all"},
		Actions:       repository.WorkflowActionList{},
		Graph:         graph,
		CreatedByID:   env.User.ID,
	})
	if err != nil {
		t.Fatalf("create workflow: %v", err)
	}
	runs, err := env.Queries.CreateWorkflowRun(ctx, repository.CreateWorkflowRunParams{
		ID:              newID(),
		WorkflowID:      wf.ID,
		WorkspaceID:     env.Workspace.ID,
		Status:          RunStatusQueued,
		TriggerType:     TriggerManual,
		TriggerPayload:  repository.WorkflowTriggerConfig{"triggered_by": env.User.ID.String()},
		ActionsSnapshot: repository.WorkflowActionList{},
		GraphSnapshot:   graph,
	})
	if err != nil || len(runs) != 1 {
		t.Fatalf("create run: %v", err)
	}
	run := runs[0]

	executeGraphInline(ctx, env.Queries, wf, run)

	finished, err := env.Queries.GetWorkflowRunById(ctx, repository.GetWorkflowRunByIdParams{ID: run.ID, WorkspaceID: run.WorkspaceID})
	if err != nil {
		t.Fatalf("load run: %v", err)
	}
	if finished.Status != RunStatusSuccess {
		t.Fatalf("run status = %q, want success", finished.Status)
	}

	taskNode, err := env.Queries.GetWorkflowRunNode(ctx, repository.GetWorkflowRunNodeParams{RunID: run.ID, NodeID: "task"})
	if err != nil || taskNode.Status != "success" {
		t.Fatalf("task node not finished: %+v, %v", taskNode, err)
	}
	taskID := toString(taskNode.Output["task_id"])
	if taskID == "" {
		t.Fatalf("task node has no task_id: %+v", taskNode.Output)
	}
	parsed, err := uuid.Parse(taskID)
	if err != nil {
		t.Fatalf("task id: %v", err)
	}
	task, err := env.Queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: parsed, WorkspaceID: env.Workspace.ID})
	if err != nil {
		t.Fatalf("load task: %v", err)
	}
	if task.Title != "1 reminder" {
		t.Fatalf("steps context did not reach the task title: %q", task.Title)
	}
}
