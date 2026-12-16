// Package tasks is the shared task domain: HTTP handlers and agent tools call
// the same functions, so the agent can never do less (or more) than the UI.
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
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrInvalidTitle     = errors.New("invalid task title")
	ErrInvalidStatus    = errors.New("invalid task status")
	ErrInvalidPriority  = errors.New("invalid task priority")
	ErrUnknownParent    = errors.New("unknown parent task")
	ErrUnknownAssignee  = errors.New("unknown assignee")
	ErrUnknownLabel     = errors.New("unknown label")
	ErrInvalidComment   = errors.New("invalid comment")
	ErrInvalidAssignees = errors.New("assignees are required")
)

const MaxTaskTitleLength = 200

var taskStatuses = []string{"todo", "in_progress", "done", "canceled"}

func NormalizeTaskTitle(title string) (string, bool) {
	title = strings.TrimSpace(title)
	if title == "" || len([]rune(title)) > MaxTaskTitleLength {
		return "", false
	}
	return title, true
}

func NormalizeTaskStatus(status string) (string, bool) {
	status = strings.TrimSpace(status)
	if status == "" {
		return "todo", true
	}
	for _, known := range taskStatuses {
		if known == status {
			return status, true
		}
	}
	return "", false
}

func NormalizeTaskPriority(priority int16) (int16, bool) {
	if priority < 0 || priority > 4 {
		return 0, false
	}
	return priority, true
}

// CreateInput is the shared create payload: the HTTP body and the agent tool
// schema both map onto it.
type CreateInput struct {
	// ID is set by the caller when the object id must be known before creation
	// (the agent proposes an action with a fixed id so undo can find it).
	ID          uuid.UUID   `json:"-"`
	Title       string      `json:"title" validate:"required"`
	Description string      `json:"description"`
	Status      string      `json:"status"`
	Priority    int16       `json:"priority"`
	DueDate     *time.Time  `json:"due_date"`
	ProjectID   *uuid.UUID  `json:"project_id"`
	ParentID    *uuid.UUID  `json:"parent_id"`
	Assignees   []uuid.UUID `json:"assignees"`
	LabelIDs    []uuid.UUID `json:"label_ids"`
	SourceType  string      `json:"source_type"`
	SourceID    *string     `json:"source_id"`
}

// Create is the one create-task path. It validates, persists the task with its
// assignees and labels in one transaction, then notifies and dispatches the
// workflow trigger after the commit.
var ErrUnknownProject = errors.New("unknown project")

// ValidateProjectID refuses a project that is not in the workspace: tasks only
// filter on workspace_id, so an unchecked id would link two tenants' rows.
func ValidateProjectID(ctx context.Context, queries *repository.Queries, workspaceID uuid.UUID, projectID *uuid.UUID) error {
	if projectID == nil || *projectID == uuid.Nil {
		return nil
	}
	if _, err := queries.GetProjectById(ctx, repository.GetProjectByIdParams{ID: *projectID, WorkspaceID: workspaceID}); err != nil {
		return ErrUnknownProject
	}
	return nil
}

func Create(ctx context.Context, actor permissions.Actor, input CreateInput) (repository.Task, error) {
	title, ok := NormalizeTaskTitle(input.Title)
	if !ok {
		return repository.Task{}, ErrInvalidTitle
	}
	status, ok := NormalizeTaskStatus(input.Status)
	if !ok {
		return repository.Task{}, ErrInvalidStatus
	}
	priority, ok := NormalizeTaskPriority(input.Priority)
	if !ok {
		return repository.Task{}, ErrInvalidPriority
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.Task{}, err
	}
	queries := repository.New(pgConn)

	if input.ParentID != nil {
		if _, err := queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: *input.ParentID, WorkspaceID: actor.WorkspaceID}); err != nil {
			return repository.Task{}, ErrUnknownParent
		}
	}
	if err := ValidateProjectID(ctx, queries, actor.WorkspaceID, input.ProjectID); err != nil {
		return repository.Task{}, err
	}

	id := input.ID
	if id == uuid.Nil {
		id, err = utils.GenerateUuidV7()
		if err != nil {
			return repository.Task{}, err
		}
	}

	sourceType := strings.TrimSpace(input.SourceType)
	if sourceType == "" {
		sourceType = "manual"
	}

	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return repository.Task{}, err
	}
	defer tx.Rollback(ctx)
	txQueries := queries.WithTx(tx)

	created, err := txQueries.CreateTask(ctx, repository.CreateTaskParams{
		ID:          id,
		WorkspaceID: actor.WorkspaceID,
		ProjectID:   ToPgUUID(input.ProjectID),
		ParentID:    ToPgUUID(input.ParentID),
		Title:       title,
		Description: input.Description,
		Status:      status,
		Priority:    priority,
		DueDate:     ToPgTimestamptz(input.DueDate),
		SourceType:  sourceType,
		SourceID:    ToPgText(input.SourceID),
		CreatedByID: actor.UserID,
	})
	if err != nil {
		return repository.Task{}, err
	}

	if err := ReplaceTaskAssignees(ctx, txQueries, id, actor.WorkspaceID, input.Assignees); err != nil {
		return repository.Task{}, err
	}
	if err := ReplaceTaskLabels(ctx, txQueries, id, actor.WorkspaceID, input.LabelIDs); err != nil {
		return repository.Task{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return repository.Task{}, err
	}

	// after the commit: a notification or trigger failure must not lose the task
	notifications.NotifyTaskAssigned(ctx, queries, created, actor.UserID, input.Assignees)
	go workflow.Dispatch(context.Background(), actor.WorkspaceID, workflow.TriggerTask, TaskTriggerPayload("created", created, input.Assignees), "task_created:"+created.ID.String())

	return created, nil
}

func ReplaceTaskAssignees(ctx context.Context, queries *repository.Queries, taskId uuid.UUID, workspaceId uuid.UUID, assignees []uuid.UUID) error {
	if err := queries.RemoveAllTaskAssignees(ctx, repository.RemoveAllTaskAssigneesParams{TaskID: taskId, WorkspaceID: workspaceId}); err != nil {
		return err
	}
	for _, assignee := range assignees {
		// the query only inserts members of this workspace, so zero rows means
		// an unknown or removed user
		rows, err := queries.AddTaskAssignee(ctx, repository.AddTaskAssigneeParams{TaskID: taskId, UserID: assignee, WorkspaceID: workspaceId})
		if err != nil {
			return err
		}
		if rows == 0 {
			return ErrUnknownAssignee
		}
	}
	return nil
}

func ReplaceTaskLabels(ctx context.Context, queries *repository.Queries, taskId uuid.UUID, workspaceId uuid.UUID, labelIds []uuid.UUID) error {
	if err := queries.RemoveAllTaskLabels(ctx, repository.RemoveAllTaskLabelsParams{TaskID: taskId, WorkspaceID: workspaceId}); err != nil {
		return err
	}
	for _, labelId := range labelIds {
		if err := queries.AddTaskLabel(ctx, repository.AddTaskLabelParams{TaskID: taskId, LabelID: labelId, WorkspaceID: workspaceId}); err != nil {
			return ErrUnknownLabel
		}
	}
	return nil
}

// TaskTriggerPayload is the data a task workflow trigger exposes.
func TaskTriggerPayload(event string, task repository.Task, assignees []uuid.UUID) repository.WorkflowTriggerConfig {
	payload := repository.WorkflowTriggerConfig{
		"event":        event,
		"task_id":      task.ID.String(),
		"title":        task.Title,
		"status":       task.Status,
		"priority":     int(task.Priority),
		"assignee_ids": utils.UUIDsToStrings(assignees),
		"workspace_id": task.WorkspaceID.String(),
	}
	if task.ProjectID.Valid {
		payload["project_id"] = uuid.UUID(task.ProjectID.Bytes).String()
	}
	return payload
}

func ToPgText(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	return value
}

func ToPgTimestamptz(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

func ToPgUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil || *id == uuid.Nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}
