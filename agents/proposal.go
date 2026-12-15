package agents

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// proposalDiff is what the approval card renders: the operation, the target
// and the proposed state.
type proposalDiff struct {
	Operation  string          `json:"operation"`
	ObjectType string          `json:"object_type"`
	ObjectID   uuid.UUID       `json:"object_id"`
	After      json.RawMessage `json:"after,omitempty"`
}

// undoPayload is stored with the action so an approved change can be reversed
// inside its undo window.
type undoPayload struct {
	Op         string          `json:"op"`
	ObjectType string          `json:"object_type"`
	ObjectID   uuid.UUID       `json:"object_id"`
	Version    *time.Time      `json:"version,omitempty"`
	Snapshot   json.RawMessage `json:"snapshot,omitempty"`
	// Assignees is the task's assignee set before an update; restore puts it
	// back because UpdateTask does not touch the join table.
	Assignees []uuid.UUID `json:"assignees,omitempty"`
}

func buildProposal(tool Tool, objectID uuid.UUID, input json.RawMessage, snapshots ...json.RawMessage) (diff json.RawMessage, undo json.RawMessage, err error) {
	var snapshot json.RawMessage
	if len(snapshots) > 0 {
		snapshot = snapshots[0]
	}
	operation := "create"
	if tool.Undo == UndoRestore {
		operation = "update"
	}

	diff, err = json.Marshal(proposalDiff{
		Operation:  operation,
		ObjectType: string(tool.ObjectType),
		ObjectID:   objectID,
		After:      input,
	})
	if err != nil {
		return nil, nil, err
	}

	if tool.Undo == UndoNone {
		return diff, nil, nil
	}

	undoOp := "delete"
	if tool.Undo == UndoRestore {
		undoOp = "restore"
	}
	undo, err = json.Marshal(undoPayload{
		Op:         undoOp,
		ObjectType: string(tool.ObjectType),
		ObjectID:   objectID,
		Snapshot:   snapshot,
	})
	if err != nil {
		return nil, nil, err
	}
	return diff, undo, nil
}

func riskName(risk Risk) string {
	if risk == RiskRead {
		return "low"
	}
	if risk == RiskHighWrite {
		return "high"
	}
	return "low"
}
