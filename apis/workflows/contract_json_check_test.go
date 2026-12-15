package workflows

import (
	"encoding/json"
	"testing"
	"time"

	"bizMate/contracts"
	"bizMate/repository"
	"bizMate/workflow"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func mustSameJSON(t *testing.T, name string, original, migrated interface{}) {
	t.Helper()
	a, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(migrated)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Fatalf("%s differs:\nold %s\nnew %s", name, a, b)
	}
}

func TestContractJSONEquivalence(t *testing.T) {
	id := uuid.New()
	now := pgtype.Timestamptz{Time: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Valid: true}
	updatedBy := pgtype.UUID{Bytes: uuid.New(), Valid: true}

	wf := repository.Workflow{
		ID: id, WorkspaceID: uuid.New(), Name: "n", Description: "d", Enabled: true,
		TriggerType: "form_response", TriggerConfig: repository.WorkflowTriggerConfig{"form_id": "x"},
		Conditions:  repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{}},
		Actions:     repository.WorkflowActionList{{Type: "notify", Config: map[string]interface{}{"title": "t"}}},
		CreatedByID: uuid.New(), UpdatedByID: updatedBy, RunCount: 2, LastRunAt: now,
		Deleted: false, CreatedAt: now, UpdatedAt: now, LastRunStatus: strPtr("success"),
		LastRunError: nil, Graph: repository.WorkflowGraph{Nodes: []repository.WorkflowNode{}, Edges: []repository.WorkflowEdge{}},
		ConsecutiveFailures: 1,
		Draft: repository.WorkflowDefinition{
			TriggerType: "manual", TriggerConfig: repository.WorkflowTriggerConfig{}, Conditions: repository.WorkflowConditionSet{Match: "", Groups: nil},
			Actions: nil, Graph: repository.WorkflowGraph{},
		},
	}
	mustSameJSON(t, "workflow", wf, contracts.WorkflowFromModel(wf))
	// created_at/updated_at are non-null columns; an invalid pgtype timestamp
	// would marshal null while time.Time cannot, so the zero row is out of scope.

	run := repository.WorkflowRun{
		ID: id, WorkflowID: uuid.New(), WorkspaceID: uuid.New(), Status: "failed", TriggerType: "task",
		TriggerPayload: repository.WorkflowTriggerConfig{"task_id": "t"}, IdempotencyKey: nil,
		ActionsSnapshot: repository.WorkflowActionList{}, ActionLog: repository.WorkflowActionLogList{},
		NextActionIndex: 1, ConditionsMatched: boolPtr(false), Depth: 0,
		RetryOf: updatedBy, Error: strPtr("boom"), StartedAt: now, ResumeAt: pgtype.Timestamptz{},
		FinishedAt: now, CreatedAt: now, ClaimedAt: now, SourceType: strPtr("task"), SourceID: nil,
		CancelRequestedAt: pgtype.Timestamptz{}, GraphSnapshot: repository.WorkflowGraph{}, DeadlineAt: now,
		OutcomeRecorded: true, RetryAttempt: 2,
	}
	mustSameJSON(t, "run", run, contracts.WorkflowRunFromModel(run))
	// created_at/deadline_at are non-null columns; an invalid pgtype timestamp
	// would marshal null while time.Time cannot, so the zero row is out of scope.
	// Every other zero field is still checked.
	zeroRun := repository.WorkflowRun{CreatedAt: now, DeadlineAt: now}
	mustSameJSON(t, "run zero", zeroRun, contracts.WorkflowRunFromModel(zeroRun))

	row := repository.ListWorkflowRunsRow{
		ID: id, WorkflowID: uuid.New(), WorkspaceID: uuid.New(), Status: "success", TriggerType: "manual",
		TriggerPayload: repository.WorkflowTriggerConfig{}, IdempotencyKey: strPtr("k"),
		ActionsSnapshot: repository.WorkflowActionList{}, ActionLog: repository.WorkflowActionLogList{},
		NextActionIndex: 0, ConditionsMatched: nil, Depth: 1, RetryOf: pgtype.UUID{}, Error: nil,
		StartedAt: now, ResumeAt: now, FinishedAt: now, CreatedAt: now, ClaimedAt: now,
		SourceType: nil, SourceID: strPtr("s"), CancelRequestedAt: now, GraphSnapshot: repository.WorkflowGraph{},
		DeadlineAt: now, OutcomeRecorded: false, RetryAttempt: 0, WorkflowName: "wf",
	}
	mustSameJSON(t, "run list item", row, contracts.WorkflowRunListItemFromRow(row))

	node := repository.WorkflowRunNode{
		RunID: id, NodeID: "a", Status: "failed", Attempt: 1,
		Output: repository.WorkflowTriggerConfig{"k": "v"}, Error: strPtr("e"),
		StartedAt: now, FinishedAt: pgtype.Timestamptz{}, ResumeAt: now,
	}
	mustSameJSON(t, "run node", node, contracts.WorkflowRunNodeFromModel(node))

	version := repository.WorkflowVersion{
		ID: id, WorkflowID: uuid.New(), WorkspaceID: uuid.New(),
		Definition:  repository.WorkflowDefinition{TriggerType: "task", TriggerConfig: repository.WorkflowTriggerConfig{"a": 1}, Conditions: repository.WorkflowConditionSet{Match: "any"}, Actions: repository.WorkflowActionList{}, Graph: repository.WorkflowGraph{}},
		CreatedByID: uuid.New(), CreatedAt: now,
	}
	mustSameJSON(t, "version", version, contracts.WorkflowVersionFromModel(version))

	templates := []workflow.Template{
		{ID: "a", Name: "n", Description: "d", Category: "c", TriggerType: "manual", TriggerConfig: repository.WorkflowTriggerConfig{"x": nil}, Conditions: repository.WorkflowConditionSet{}, Actions: repository.WorkflowActionList{}},
		{ID: "b"},
	}
	mustSameJSON(t, "templates", templates, templateContracts(templates))

	result := workflow.TestRunResult{
		ConditionsMatched: false,
		FailedConditions:  []workflow.ConditionCheck{{Field: "f", Operator: "equals", Expected: 1, Actual: nil, Exists: false}},
		Actions: []workflow.TestAction{
			{Type: "notify", Status: "would_run", Config: map[string]interface{}{}, Note: ""},
			{Type: "notify", Status: "would_run", Config: nil, Note: "n"},
		},
	}
	mustSameJSON(t, "test result", result, testResultContract(result))
	empty := workflow.TestRunResult{FailedConditions: []workflow.ConditionCheck{}, Actions: []workflow.TestAction{}}
	mustSameJSON(t, "test result empty", empty, testResultContract(empty))
	nilSlices := workflow.TestRunResult{}
	mustSameJSON(t, "test result nil", nilSlices, testResultContract(nilSlices))
}

func strPtr(v string) *string { return &v }
func boolPtr(v bool) *bool    { return &v }
