// Package tasks is the task use-case layer: shared helpers plus the side effects (notifications,
// workflow triggers) that belong to a real task change.
package tasks

import (
	"context"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/domain/workflow"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/notifications"
	"bizMate/internal/services/permissions"
	"bizMate/internal/services/taskcore"

	"github.com/google/uuid"
)

// Create is the HTTP/agent create path: core validation and persistence, then notify and dispatch.
func Create(ctx context.Context, actor permissions.Actor, input taskcore.CreateInput) (repository.Task, error) {
	created, err := taskcore.Create(ctx, actor, input)
	if err != nil {
		return repository.Task{}, err
	}

	// after the commit: a notification or trigger failure must not lose the task
	if pgConn, err := dbx.GetPostgresDB(); err == nil {
		notifications.NotifyTaskAssigned(ctx, repository.New(pgConn), created, actor.UserID, input.Assignees)
	}
	go workflow.Dispatch(context.Background(), actor.WorkspaceID, workflow.TriggerTask, TaskTriggerPayload("created", created, input.Assignees), "task_created:"+created.ID.String())

	return created, nil
}

// TaskTriggerPayload is the data a task workflow trigger exposes.
func TaskTriggerPayload(event string, task repository.Task, assignees []uuid.UUID) model.WorkflowTriggerConfig {
	payload := model.WorkflowTriggerConfig{
		"event":        event,
		"task_id":      task.ID.String(),
		"title":        task.Title,
		"status":       task.Status,
		"priority":     int(task.Priority),
		"assignee_ids": shared.UUIDsToStrings(assignees),
		"workspace_id": task.WorkspaceID.String(),
	}
	if task.ProjectID.Valid {
		payload["project_id"] = uuid.UUID(task.ProjectID.Bytes).String()
	}
	return payload
}
