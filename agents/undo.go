package agents

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrUndoNotAllowed   = errors.New("undo not allowed")
	ErrUndoWindowClosed = errors.New("undo window closed")
	ErrUndoConflict     = errors.New("undo conflict")
)

// ExecuteUndo reverses one completed action inside its undo window. It is
// idempotent: an action that is no longer done is refused.
func ExecuteUndo(ctx context.Context, queries *repository.Queries, workspaceID, actionID uuid.UUID) (repository.AgentAction, error) {
	action, err := queries.GetAgentAction(ctx, actionID)
	if err != nil {
		return repository.AgentAction{}, err
	}
	if action.Status != "done" {
		return repository.AgentAction{}, ErrUndoNotAllowed
	}
	if action.UndoPayload == nil || !action.UndoExpiresAt.Valid || action.UndoExpiresAt.Time.Before(time.Now()) {
		return repository.AgentAction{}, ErrUndoWindowClosed
	}

	var payload struct {
		Op         string          `json:"op"`
		ObjectType string          `json:"object_type"`
		ObjectID   uuid.UUID       `json:"object_id"`
		Version    *time.Time      `json:"version,omitempty"`
		Snapshot   json.RawMessage `json:"snapshot,omitempty"`
	}
	if err := json.Unmarshal(action.UndoPayload, &payload); err != nil {
		return repository.AgentAction{}, ErrUndoNotAllowed
	}

	if payload.Version != nil && payload.ObjectType == string(repository.TaskObjectType) {
		task, err := queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: payload.ObjectID, WorkspaceID: workspaceID})
		if err != nil {
			return repository.AgentAction{}, err
		}
		if !task.UpdatedAt.Time.Equal(*payload.Version) {
			return repository.AgentAction{}, ErrUndoConflict
		}
	}

	switch payload.Op {
	case "delete":
		if payload.ObjectType != string(repository.TaskObjectType) {
			return repository.AgentAction{}, ErrUndoNotAllowed
		}
		if err := queries.DeleteTask(ctx, repository.DeleteTaskParams{ID: payload.ObjectID, WorkspaceID: workspaceID}); err != nil {
			return repository.AgentAction{}, err
		}
	case "restore":
		if payload.ObjectType != string(repository.TaskObjectType) || len(payload.Snapshot) == 0 {
			return repository.AgentAction{}, ErrUndoNotAllowed
		}
		var before repository.Task
		if err := json.Unmarshal(payload.Snapshot, &before); err != nil {
			return repository.AgentAction{}, ErrUndoNotAllowed
		}
		current, err := queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: payload.ObjectID, WorkspaceID: workspaceID})
		if err != nil {
			return repository.AgentAction{}, err
		}
		if !current.UpdatedAt.Time.Equal(before.UpdatedAt.Time) {
			return repository.AgentAction{}, ErrUndoConflict
		}
		if err := queries.UpdateTask(ctx, repository.UpdateTaskParams{
			Title:       before.Title,
			Description: before.Description,
			Status:      before.Status,
			Priority:    before.Priority,
			DueDate:     before.DueDate,
			ProjectID:   before.ProjectID,
			ID:          before.ID,
			WorkspaceID: before.WorkspaceID,
		}); err != nil {
			return repository.AgentAction{}, err
		}
	default:
		return repository.AgentAction{}, ErrUndoNotAllowed
	}

	updated, err := queries.SetAgentActionStatus(ctx, repository.SetAgentActionStatusParams{
		ID:         action.ID,
		Status:     "undone",
		ExecutedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true},
		Status_2:   "done",
	})
	if err != nil {
		return repository.AgentAction{}, err
	}

	run, err := queries.GetAgentRun(ctx, action.RunID)
	if err == nil {
		_, _ = (RunStore{Queries: queries}).AppendEvent(ctx, run.ID, "action.undone", map[string]interface{}{"actionId": action.ID.String()})
		go utils.LogInfo(repository.AgentEventActionUndone, "", workspaceID, repository.AgentObjectType, repository.LogData{
			"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "action_id": action.ID.String(),
		})
	}

	return updated, nil
}
