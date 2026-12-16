package tasks

import (
	"context"
	"errors"
	"strings"
	"time"

	"bizMate/repository"
	"bizMate/services/notifications"
	"bizMate/services/permissions"
	"bizMate/utils"
	"bizMate/workflow"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrTaskNotFound = errors.New("task not found")

type GetInput struct {
	ID uuid.UUID `json:"id" validate:"required"`
}

func Get(ctx context.Context, actor permissions.Actor, input GetInput) (repository.Task, error) {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.Task{}, err
	}
	task, err := repository.New(pgConn).GetTaskById(ctx, repository.GetTaskByIdParams{ID: input.ID, WorkspaceID: actor.WorkspaceID})
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.Task{}, ErrTaskNotFound
	}
	return task, err
}

type UpdateInput struct {
	ID          uuid.UUID  `json:"id" validate:"required"`
	Title       *string    `json:"title"`
	Description *string    `json:"description"`
	Priority    *int16     `json:"priority"`
	DueDate     *time.Time `json:"due_date"`
	ProjectID   *uuid.UUID `json:"project_id"`
}

// Update changes the editable fields of a task and dispatches the task trigger.
// Nil fields are left untouched: the agent tool may send only what it means to
// change, while the UI sends every field.
func Update(ctx context.Context, actor permissions.Actor, input UpdateInput) (repository.Task, error) {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.Task{}, err
	}
	queries := repository.New(pgConn)

	if err := ValidateProjectID(ctx, queries, actor.WorkspaceID, input.ProjectID); err != nil {
		return repository.Task{}, err
	}

	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return repository.Task{}, err
	}
	defer tx.Rollback(ctx)
	txQueries := queries.WithTx(tx)

	// row lock: a concurrent status change must not be reverted by this write
	existing, err := txQueries.GetTaskByIdForUpdate(ctx, repository.GetTaskByIdForUpdateParams{ID: input.ID, WorkspaceID: actor.WorkspaceID})
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.Task{}, ErrTaskNotFound
	}
	if err != nil {
		return repository.Task{}, err
	}

	title := existing.Title
	if input.Title != nil {
		normalized, ok := NormalizeTaskTitle(*input.Title)
		if !ok {
			return repository.Task{}, ErrInvalidTitle
		}
		title = normalized
	}
	description := existing.Description
	if input.Description != nil {
		description = *input.Description
	}
	priority := existing.Priority
	if input.Priority != nil {
		normalized, ok := NormalizeTaskPriority(*input.Priority)
		if !ok {
			return repository.Task{}, ErrInvalidPriority
		}
		priority = normalized
	}
	dueDate := existing.DueDate
	if input.DueDate != nil {
		dueDate = ToPgTimestamptz(input.DueDate)
	}
	projectID := existing.ProjectID
	if input.ProjectID != nil {
		projectID = ToPgUUID(input.ProjectID)
	}

	dueDateChanged := existing.DueDate.Valid != dueDate.Valid || (dueDate.Valid && !existing.DueDate.Time.Equal(dueDate.Time))

	if err := txQueries.UpdateTask(ctx, repository.UpdateTaskParams{
		ID:          existing.ID,
		WorkspaceID: actor.WorkspaceID,
		Title:       title,
		Description: description,
		Status:      existing.Status,
		Priority:    priority,
		DueDate:     dueDate,
		ProjectID:   projectID,
		UpdatedByID: ToPgUUID(&actor.UserID),
	}); err != nil {
		return repository.Task{}, err
	}

	if dueDateChanged {
		// a moved deadline deserves fresh due-soon/overdue notices
		if err := txQueries.DeleteTaskReminders(ctx, existing.ID); err != nil {
			return repository.Task{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return repository.Task{}, err
	}

	updated, err := queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: existing.ID, WorkspaceID: actor.WorkspaceID})
	if err != nil {
		return repository.Task{}, err
	}

	assignees, err := queries.ListTaskAssignees(ctx, repository.ListTaskAssigneesParams{TaskID: updated.ID, WorkspaceID: actor.WorkspaceID})
	if err != nil {
		return repository.Task{}, err
	}
	assigneeIds := make([]uuid.UUID, 0, len(assignees))
	for _, assignee := range assignees {
		assigneeIds = append(assigneeIds, assignee.ID)
	}
	go workflow.Dispatch(context.Background(), actor.WorkspaceID, workflow.TriggerTask, TaskTriggerPayload("updated", updated, assigneeIds), "task_updated:"+updated.ID.String()+":"+updated.UpdatedAt.Time.Format(time.RFC3339Nano))

	return updated, nil
}

type StatusInput struct {
	ID     uuid.UUID `json:"id" validate:"required"`
	Status string    `json:"status" validate:"required"`
}

func UpdateStatus(ctx context.Context, actor permissions.Actor, input StatusInput) (repository.Task, error) {
	if strings.TrimSpace(input.Status) == "" {
		return repository.Task{}, ErrInvalidStatus
	}
	status, ok := NormalizeTaskStatus(input.Status)
	if !ok {
		return repository.Task{}, ErrInvalidStatus
	}

	existing, err := Get(ctx, actor, GetInput{ID: input.ID})
	if err != nil {
		return repository.Task{}, err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.Task{}, err
	}
	queries := repository.New(pgConn)
	rows, err := queries.UpdateTaskStatus(ctx, repository.UpdateTaskStatusParams{
		ID:          existing.ID,
		WorkspaceID: actor.WorkspaceID,
		Status:      status,
		UpdatedByID: ToPgUUID(&actor.UserID),
	})
	if err != nil {
		return repository.Task{}, err
	}
	if rows == 0 {
		return repository.Task{}, ErrTaskNotFound
	}

	go workflow.Dispatch(context.Background(), actor.WorkspaceID, workflow.TriggerTask, repository.WorkflowTriggerConfig{
		"event":        "status_changed",
		"task_id":      existing.ID.String(),
		"status":       status,
		"workspace_id": actor.WorkspaceID.String(),
	}, "task_status:"+existing.ID.String()+":"+status)

	existing.Status = status
	return existing, nil
}

type AssignInput struct {
	ID uuid.UUID `json:"id" validate:"required"`
	// a pointer tells "replace with nobody" apart from "assignees omitted"
	Assignees *[]uuid.UUID `json:"assignees" validate:"required"`
}

func Assign(ctx context.Context, actor permissions.Actor, input AssignInput) (repository.Task, error) {
	if input.Assignees == nil {
		return repository.Task{}, ErrInvalidAssignees
	}
	existing, err := Get(ctx, actor, GetInput{ID: input.ID})
	if err != nil {
		return repository.Task{}, err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.Task{}, err
	}
	queries := repository.New(pgConn)

	current, err := queries.ListTaskAssignees(ctx, repository.ListTaskAssigneesParams{TaskID: existing.ID, WorkspaceID: actor.WorkspaceID})
	if err != nil {
		return repository.Task{}, err
	}
	already := map[uuid.UUID]bool{}
	for _, assignee := range current {
		already[assignee.ID] = true
	}
	newlyAssigned := []uuid.UUID{}
	for _, assignee := range *input.Assignees {
		if !already[assignee] {
			newlyAssigned = append(newlyAssigned, assignee)
		}
	}

	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return repository.Task{}, err
	}
	defer tx.Rollback(ctx)
	txQueries := queries.WithTx(tx)
	if err := ReplaceTaskAssignees(ctx, txQueries, existing.ID, actor.WorkspaceID, *input.Assignees); err != nil {
		return repository.Task{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return repository.Task{}, err
	}

	notifications.NotifyTaskAssigned(ctx, queries, existing, actor.UserID, newlyAssigned)
	go workflow.Dispatch(context.Background(), actor.WorkspaceID, workflow.TriggerTask, TaskTriggerPayload("updated", existing, *input.Assignees), "task_updated:"+existing.ID.String()+":"+time.Now().UTC().Format(time.RFC3339Nano))

	return existing, nil
}

type CommentInput struct {
	ID   uuid.UUID `json:"id" validate:"required"`
	Body string    `json:"body"`
}

func Comment(ctx context.Context, actor permissions.Actor, input CommentInput) (repository.TaskComment, error) {
	body := strings.TrimSpace(input.Body)
	if body == "" || len([]rune(body)) > 2000 {
		return repository.TaskComment{}, ErrInvalidComment
	}

	task, err := Get(ctx, actor, GetInput{ID: input.ID})
	if err != nil {
		return repository.TaskComment{}, err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.TaskComment{}, err
	}
	queries := repository.New(pgConn)

	commentId, err := utils.GenerateUuidV7()
	if err != nil {
		return repository.TaskComment{}, err
	}
	comment, err := queries.CreateTaskComment(ctx, repository.CreateTaskCommentParams{
		ID:          commentId,
		TaskID:      task.ID,
		WorkspaceID: actor.WorkspaceID,
		Body:        body,
		CreatedByID: actor.UserID,
	})
	if err != nil {
		return repository.TaskComment{}, err
	}

	assignees, err := queries.ListTaskAssignees(ctx, repository.ListTaskAssigneesParams{TaskID: task.ID, WorkspaceID: actor.WorkspaceID})
	if err == nil {
		assigneeIds := make([]uuid.UUID, 0, len(assignees))
		for _, assignee := range assignees {
			assigneeIds = append(assigneeIds, assignee.ID)
		}
		notifications.NotifyTaskComment(ctx, queries, task, actor.UserID, assigneeIds, comment.ID)
	}

	return comment, nil
}
