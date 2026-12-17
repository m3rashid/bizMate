package agents

import (
	"encoding/json"
	"testing"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
)

func TestBuildProposalCreate(t *testing.T) {
	objectID := uuid.New()
	tool := Tool{Name: "tasks.create", ObjectType: repository.TaskObjectType, Undo: UndoDelete}

	diff, undo, err := buildProposal(tool, objectID, json.RawMessage(`{"title":"Write docs"}`))
	if err != nil {
		t.Fatalf("buildProposal() error = %v", err)
	}

	var parsedDiff proposalDiff
	if err := json.Unmarshal(diff, &parsedDiff); err != nil {
		t.Fatalf("diff is not valid json: %v", err)
	}
	if parsedDiff.Operation != "create" || parsedDiff.ObjectID != objectID || string(parsedDiff.After) != `{"title":"Write docs"}` {
		t.Fatalf("unexpected diff: %+v", parsedDiff)
	}

	var parsedUndo undoPayload
	if err := json.Unmarshal(undo, &parsedUndo); err != nil {
		t.Fatalf("undo is not valid json: %v", err)
	}
	if parsedUndo.Op != "delete" || parsedUndo.ObjectType != string(repository.TaskObjectType) || parsedUndo.ObjectID != objectID {
		t.Fatalf("unexpected undo payload: %+v", parsedUndo)
	}
}

func TestBuildProposalWithoutUndo(t *testing.T) {
	diff, undo, err := buildProposal(Tool{ObjectType: repository.TaskObjectType, Undo: UndoNone}, uuid.New(), json.RawMessage(`{}`))
	if err != nil || diff == nil {
		t.Fatalf("diff = %s, err = %v", diff, err)
	}
	if undo != nil {
		t.Fatalf("undo = %s, want nil", undo)
	}
}

func TestBuildProposalUpdate(t *testing.T) {
	tool := Tool{ObjectType: repository.WorkflowObjectType, Undo: UndoRestore}
	diff, undo, err := buildProposal(tool, uuid.New(), json.RawMessage(`{"enabled":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var parsedDiff proposalDiff
	_ = json.Unmarshal(diff, &parsedDiff)
	if parsedDiff.Operation != "update" {
		t.Fatalf("operation = %q, want update", parsedDiff.Operation)
	}
	var parsedUndo undoPayload
	_ = json.Unmarshal(undo, &parsedUndo)
	if parsedUndo.Op != "restore" {
		t.Fatalf("undo op = %q, want restore", parsedUndo.Op)
	}
}
