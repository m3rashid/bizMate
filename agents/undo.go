package agents

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
)

var (
	ErrUndoNotAllowed   = errors.New("undo not allowed")
	ErrUndoWindowClosed = errors.New("undo window closed")
	ErrUndoConflict     = errors.New("undo conflict")
)

// ExecuteUndo reverses one completed action inside its undo window. It is
// idempotent: an action that is no longer done is refused. The version check
// and the mutation share one transaction with a row lock on the object.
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

	var payload undoPayload
	if err := json.Unmarshal(action.UndoPayload, &payload); err != nil {
		return repository.AgentAction{}, ErrUndoNotAllowed
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.AgentAction{}, err
	}
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return repository.AgentAction{}, err
	}
	defer tx.Rollback(ctx)
	q := queries.WithTx(tx)

	switch payload.Op {
	case "delete":
		if payload.ObjectType != string(repository.TaskObjectType) {
			return repository.AgentAction{}, ErrUndoNotAllowed
		}
		if payload.Version != nil {
			task, err := q.GetTaskByIdForUpdate(ctx, repository.GetTaskByIdForUpdateParams{ID: payload.ObjectID, WorkspaceID: workspaceID})
			if err != nil {
				return repository.AgentAction{}, err
			}
			if !task.UpdatedAt.Time.Equal(*payload.Version) {
				return repository.AgentAction{}, ErrUndoConflict
			}
		}
		if err := q.DeleteTask(ctx, repository.DeleteTaskParams{ID: payload.ObjectID, WorkspaceID: workspaceID}); err != nil {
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
		current, err := q.GetTaskByIdForUpdate(ctx, repository.GetTaskByIdForUpdateParams{ID: payload.ObjectID, WorkspaceID: workspaceID})
		if err != nil {
			return repository.AgentAction{}, err
		}
		expected := before.UpdatedAt.Time
		if payload.Version != nil {
			expected = *payload.Version
		}
		if !current.UpdatedAt.Time.Equal(expected) {
			return repository.AgentAction{}, ErrUndoConflict
		}
		if err := q.UpdateTask(ctx, repository.UpdateTaskParams{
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
		if len(payload.Assignees) > 0 {
			if err := q.RemoveAllTaskAssignees(ctx, repository.RemoveAllTaskAssigneesParams{TaskID: payload.ObjectID, WorkspaceID: workspaceID}); err != nil {
				return repository.AgentAction{}, err
			}
			for _, assignee := range payload.Assignees {
				if _, err := q.AddTaskAssignee(ctx, repository.AddTaskAssigneeParams{TaskID: payload.ObjectID, UserID: assignee, WorkspaceID: workspaceID}); err != nil {
					return repository.AgentAction{}, err
				}
			}
		}
	default:
		return repository.AgentAction{}, ErrUndoNotAllowed
	}

	updated, err := q.SetAgentActionStatus(ctx, repository.SetAgentActionStatusParams{
		ID:         action.ID,
		Status:     "undone",
		ExecutedAt: action.ExecutedAt,
		Status_2:   "done",
	})
	if err != nil {
		return repository.AgentAction{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return repository.AgentAction{}, err
	}

	if run, err := queries.GetAgentRun(ctx, action.RunID); err == nil {
		_, _ = (RunStore{Queries: queries}).AppendEvent(ctx, run.ID, "action.undone", map[string]interface{}{"actionId": action.ID.String()})
		go utils.LogInfo(repository.AgentEventActionUndone, "", workspaceID, repository.AgentObjectType, repository.LogData{
			"agent_id": run.AgentID.String(), "owner_id": run.OwnerID.String(), "action_id": action.ID.String(),
		})
	}

	return updated, nil
}
