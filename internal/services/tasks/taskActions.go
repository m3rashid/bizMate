package tasks

import (
	"context"
	"errors"
	"strings"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/domain/workflow"
	"bizMate/internal/platform/shared"
	"bizMate/internal/platform/storage"
	"bizMate/internal/services/notifications"
	"bizMate/internal/services/permissions"
	"bizMate/internal/services/taskcore"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var ErrTaskNotFound = errors.New("task not found")
var ErrInvalidComment = errors.New("invalid comment")
var ErrInvalidChecklist = errors.New("invalid checklist item")
var ErrInvalidLabel = errors.New("invalid label")

type GetInput struct {
	ID uuid.UUID `json:"id" validate:"required"`
}

func Get(ctx context.Context, actor permissions.Actor, input GetInput) (repository.Task, error) {
	pgConn, err := dbx.GetPostgresDB()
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
	ID          uuid.UUID    `json:"id" validate:"required"`
	Title       *string      `json:"title"`
	Description *string      `json:"description"`
	Status      *string      `json:"status"`
	Priority    *int16       `json:"priority"`
	DueDate     *time.Time   `json:"due_date"`
	ProjectID   *uuid.UUID   `json:"project_id"`
	Assignees   *[]uuid.UUID `json:"assignees"`
	LabelIDs    *[]uuid.UUID `json:"label_ids"`
}

// Update changes editable fields (nil stays untouched), replaces assignees/labels when given, and
// dispatches the trigger once; the row lock keeps a concurrent status change from being reverted.
func Update(ctx context.Context, actor permissions.Actor, input UpdateInput) (repository.Task, error) {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return repository.Task{}, err
	}
	queries := repository.New(pgConn)

	if err := taskcore.ValidateProjectID(ctx, queries, actor.WorkspaceID, input.ProjectID); err != nil {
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
		normalized, ok := taskcore.NormalizeTaskTitle(*input.Title)
		if !ok {
			return repository.Task{}, taskcore.ErrInvalidTitle
		}
		title = normalized
	}
	description := existing.Description
	if input.Description != nil {
		description = *input.Description
	}
	priority := existing.Priority
	if input.Priority != nil {
		normalized, ok := taskcore.NormalizeTaskPriority(*input.Priority)
		if !ok {
			return repository.Task{}, taskcore.ErrInvalidPriority
		}
		priority = normalized
	}
	dueDate := existing.DueDate
	if input.DueDate != nil {
		dueDate = taskcore.ToPgTimestamptz(input.DueDate)
	}
	projectID := existing.ProjectID
	if input.ProjectID != nil {
		projectID = taskcore.ToPgUUID(input.ProjectID)
	}
	status := existing.Status
	if input.Status != nil {
		normalized, ok := taskcore.NormalizeTaskStatus(*input.Status)
		if !ok {
			return repository.Task{}, taskcore.ErrInvalidStatus
		}
		status = normalized
	}

	// read the current assignees before replacing them: only the new ones get a notification
	newlyAssigned := []uuid.UUID{}
	if input.Assignees != nil {
		current, err := txQueries.ListTaskAssignees(ctx, repository.ListTaskAssigneesParams{TaskID: existing.ID, WorkspaceID: actor.WorkspaceID})
		if err != nil {
			return repository.Task{}, err
		}
		already := make(map[uuid.UUID]bool, len(current))
		for _, assignee := range current {
			already[assignee.ID] = true
		}
		for _, assignee := range *input.Assignees {
			if !already[assignee] {
				newlyAssigned = append(newlyAssigned, assignee)
			}
		}
	}

	dueDateChanged := existing.DueDate.Valid != dueDate.Valid || (dueDate.Valid && !existing.DueDate.Time.Equal(dueDate.Time))

	if err := txQueries.UpdateTask(ctx, repository.UpdateTaskParams{
		ID:          existing.ID,
		WorkspaceID: actor.WorkspaceID,
		Title:       title,
		Description: description,
		Status:      status,
		Priority:    priority,
		DueDate:     dueDate,
		ProjectID:   projectID,
		UpdatedByID: taskcore.ToPgUUID(&actor.UserID),
	}); err != nil {
		return repository.Task{}, err
	}

	if dueDateChanged {
		// a moved deadline deserves fresh due-soon/overdue notices
		if err := txQueries.DeleteTaskReminders(ctx, existing.ID); err != nil {
			return repository.Task{}, err
		}
	}

	if input.Assignees != nil {
		if err := taskcore.ReplaceTaskAssignees(ctx, txQueries, existing.ID, actor.WorkspaceID, *input.Assignees); err != nil {
			return repository.Task{}, err
		}
	}
	if input.LabelIDs != nil {
		if err := taskcore.ReplaceTaskLabels(ctx, txQueries, existing.ID, actor.WorkspaceID, *input.LabelIDs); err != nil {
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
	if input.Assignees != nil {
		notifications.NotifyTaskAssigned(ctx, queries, updated, actor.UserID, newlyAssigned)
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
		return repository.Task{}, taskcore.ErrInvalidStatus
	}
	status, ok := taskcore.NormalizeTaskStatus(input.Status)
	if !ok {
		return repository.Task{}, taskcore.ErrInvalidStatus
	}

	existing, err := Get(ctx, actor, GetInput{ID: input.ID})
	if err != nil {
		return repository.Task{}, err
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return repository.Task{}, err
	}
	queries := repository.New(pgConn)
	rows, err := queries.UpdateTaskStatus(ctx, repository.UpdateTaskStatusParams{
		ID:          existing.ID,
		WorkspaceID: actor.WorkspaceID,
		Status:      status,
		UpdatedByID: taskcore.ToPgUUID(&actor.UserID),
	})
	if err != nil {
		return repository.Task{}, err
	}
	if rows == 0 {
		return repository.Task{}, ErrTaskNotFound
	}

	go workflow.Dispatch(context.Background(), actor.WorkspaceID, workflow.TriggerTask, model.WorkflowTriggerConfig{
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
		return repository.Task{}, taskcore.ErrInvalidAssignees
	}
	existing, err := Get(ctx, actor, GetInput{ID: input.ID})
	if err != nil {
		return repository.Task{}, err
	}

	pgConn, err := dbx.GetPostgresDB()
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
	if err := taskcore.ReplaceTaskAssignees(ctx, txQueries, existing.ID, actor.WorkspaceID, *input.Assignees); err != nil {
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

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return repository.TaskComment{}, err
	}
	queries := repository.New(pgConn)

	commentId, err := shared.GenerateUuidV7()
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

type DeleteInput struct {
	ID uuid.UUID `json:"id" validate:"required"`
}

func Delete(ctx context.Context, actor permissions.Actor, input DeleteInput) (uuid.UUID, error) {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return uuid.Nil, err
	}
	queries := repository.New(pgConn)

	if _, err := queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: input.ID, WorkspaceID: actor.WorkspaceID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrTaskNotFound
		}
		return uuid.Nil, err
	}
	if err := queries.DeleteTask(ctx, repository.DeleteTaskParams{ID: input.ID, WorkspaceID: actor.WorkspaceID}); err != nil {
		return uuid.Nil, err
	}

	attachments, err := queries.ListTaskAttachments(ctx, repository.ListTaskAttachmentsParams{TaskID: input.ID, WorkspaceID: actor.WorkspaceID})
	if err == nil {
		for _, attachment := range attachments {
			if asset, err := queries.GetAsset(ctx, repository.GetAssetParams{ID: attachment.AssetID, WorkspaceID: actor.WorkspaceID}); err == nil {
				_ = storage.Delete(ctx, queries, asset)
			}
			_ = queries.DeleteTaskAttachment(ctx, repository.DeleteTaskAttachmentParams{ID: attachment.ID, TaskID: input.ID, WorkspaceID: actor.WorkspaceID})
		}
	}
	return input.ID, nil
}

type CommentDeleteInput struct {
	TaskID    uuid.UUID `json:"task_id" validate:"required"`
	CommentID uuid.UUID `json:"comment_id" validate:"required"`
}

func DeleteComment(ctx context.Context, actor permissions.Actor, input CommentDeleteInput) (uuid.UUID, error) {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return uuid.Nil, err
	}
	return input.CommentID, repository.New(pgConn).DeleteTaskComment(ctx, repository.DeleteTaskCommentParams{
		ID: input.CommentID, TaskID: input.TaskID, WorkspaceID: actor.WorkspaceID,
	})
}

const MaxChecklistTextLength = 500

// NormalizeChecklistText trims and bounds a checklist label.
func NormalizeChecklistText(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" || len([]rune(text)) > MaxChecklistTextLength {
		return "", false
	}
	return text, true
}

type ChecklistAddInput struct {
	TaskID   uuid.UUID `json:"task_id" validate:"required"`
	Text     string    `json:"text" validate:"required"`
	Position int32     `json:"position"`
}

func AddChecklistItem(ctx context.Context, actor permissions.Actor, input ChecklistAddInput) (repository.TaskChecklistItem, error) {
	text, ok := NormalizeChecklistText(input.Text)
	if !ok {
		return repository.TaskChecklistItem{}, ErrInvalidChecklist
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return repository.TaskChecklistItem{}, err
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetTaskById(ctx, repository.GetTaskByIdParams{ID: input.TaskID, WorkspaceID: actor.WorkspaceID}); err != nil {
		return repository.TaskChecklistItem{}, ErrTaskNotFound
	}
	id, err := shared.GenerateUuidV7()
	if err != nil {
		return repository.TaskChecklistItem{}, err
	}
	return queries.CreateTaskChecklistItem(ctx, repository.CreateTaskChecklistItemParams{
		ID: id, TaskID: input.TaskID, WorkspaceID: actor.WorkspaceID,
		Text: text, Done: false, Position: input.Position,
	})
}

type ChecklistUpdateInput struct {
	TaskID   uuid.UUID `json:"task_id" validate:"required"`
	ItemID   uuid.UUID `json:"item_id" validate:"required"`
	Text     string    `json:"text" validate:"required"`
	Done     bool      `json:"done"`
	Position int32     `json:"position"`
}

func UpdateChecklistItem(ctx context.Context, actor permissions.Actor, input ChecklistUpdateInput) (uuid.UUID, error) {
	text, ok := NormalizeChecklistText(input.Text)
	if !ok {
		return uuid.Nil, ErrInvalidChecklist
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return uuid.Nil, err
	}
	return input.ItemID, repository.New(pgConn).UpdateTaskChecklistItem(ctx, repository.UpdateTaskChecklistItemParams{
		ID: input.ItemID, TaskID: input.TaskID, WorkspaceID: actor.WorkspaceID,
		Text: text, Done: input.Done, Position: input.Position,
	})
}

type ChecklistDeleteInput struct {
	TaskID uuid.UUID `json:"task_id" validate:"required"`
	ItemID uuid.UUID `json:"item_id" validate:"required"`
}

func DeleteChecklistItem(ctx context.Context, actor permissions.Actor, input ChecklistDeleteInput) (uuid.UUID, error) {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return uuid.Nil, err
	}
	return input.ItemID, repository.New(pgConn).DeleteTaskChecklistItem(ctx, repository.DeleteTaskChecklistItemParams{
		ID: input.ItemID, TaskID: input.TaskID, WorkspaceID: actor.WorkspaceID,
	})
}

type LabelCreateInput struct {
	Name  string `json:"name" validate:"required"`
	Color string `json:"color"`
}

func CreateLabel(ctx context.Context, actor permissions.Actor, input LabelCreateInput) (repository.TaskLabel, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 50 {
		return repository.TaskLabel{}, ErrInvalidLabel
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return repository.TaskLabel{}, err
	}
	id, err := shared.GenerateUuidV7()
	if err != nil {
		return repository.TaskLabel{}, err
	}
	return repository.New(pgConn).CreateTaskLabel(ctx, repository.CreateTaskLabelParams{
		ID: id, WorkspaceID: actor.WorkspaceID, Name: name, Color: strings.TrimSpace(input.Color),
	})
}

type LabelDeleteInput struct {
	ID uuid.UUID `json:"id" validate:"required"`
}

func DeleteLabel(ctx context.Context, actor permissions.Actor, input LabelDeleteInput) (uuid.UUID, error) {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return uuid.Nil, err
	}
	return input.ID, repository.New(pgConn).DeleteTaskLabel(ctx, repository.DeleteTaskLabelParams{ID: input.ID, WorkspaceID: actor.WorkspaceID})
}

func ListLabels(ctx context.Context, actor permissions.Actor, _ struct{}) ([]repository.TaskLabel, error) {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return nil, err
	}
	return repository.New(pgConn).ListTaskLabels(ctx, actor.WorkspaceID)
}
