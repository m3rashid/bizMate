package contracts

import (
	"time"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// optionalUUID keeps a nullable uuid column nullable in the JSON payload.
func optionalUUID(value pgtype.UUID) *string {
	if !value.Valid {
		return nil
	}
	out := uuid.UUID(value.Bytes).String()
	return &out
}

// requiredUUID renders a uuid sqlc types as nullable but whose query (NOT NULL, inner join) guarantees a value.
func requiredUUID(value pgtype.UUID) string {
	return uuid.UUID(value.Bytes).String()
}

type Task struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	ProjectID   *string    `json:"project_id"`
	ParentID    *string    `json:"parent_id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Priority    int16      `json:"priority"`
	DueDate     *time.Time `json:"due_date"`
	SourceType  string     `json:"source_type"`
	SourceID    *string    `json:"source_id"`
	CreatedByID uuid.UUID  `json:"created_by_id"`
	UpdatedByID *string    `json:"updated_by_id"`
	Deleted     bool       `json:"deleted"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func TaskFromModel(task repository.Task) Task {
	return Task{
		ID:          task.ID,
		WorkspaceID: task.WorkspaceID,
		ProjectID:   optionalUUID(task.ProjectID),
		ParentID:    optionalUUID(task.ParentID),
		Title:       task.Title,
		Description: task.Description,
		Status:      task.Status,
		Priority:    task.Priority,
		DueDate:     optionalTime(task.DueDate),
		SourceType:  task.SourceType,
		SourceID:    task.SourceID,
		CreatedByID: task.CreatedByID,
		UpdatedByID: optionalUUID(task.UpdatedByID),
		Deleted:     task.Deleted,
		CreatedAt:   task.CreatedAt.Time,
		UpdatedAt:   task.UpdatedAt.Time,
	}
}

func TasksFromModels(tasks []repository.Task) []Task {
	out := make([]Task, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, TaskFromModel(task))
	}
	return out
}

// TaskStatus is the task lifecycle state.
type TaskStatus string

const (
	TaskStatusTodo       TaskStatus = "todo"
	TaskStatusInProgress TaskStatus = "in_progress"
	TaskStatusDone       TaskStatus = "done"
	TaskStatusCanceled   TaskStatus = "canceled"
)

type TaskAssignee struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Avatar string    `json:"avatar"`
}

func TaskAssigneeFromUser(id uuid.UUID, name, email, avatar string) TaskAssignee {
	return TaskAssignee{ID: id, Name: name, Email: email, Avatar: avatar}
}

// TaskLabel is one workspace label; CreatedAt is nullable because the list endpoint builds from relation rows.
type TaskLabel struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"workspace_id"`
	Name        string     `json:"name"`
	Color       string     `json:"color"`
	CreatedAt   *time.Time `json:"created_at"`
}

func TaskLabelFromModel(label repository.TaskLabel) TaskLabel {
	return TaskLabel{
		ID:          label.ID,
		WorkspaceID: label.WorkspaceID,
		Name:        label.Name,
		Color:       label.Color,
		CreatedAt:   optionalTime(label.CreatedAt),
	}
}

func TaskLabelsFromModels(labels []repository.TaskLabel) []TaskLabel {
	out := make([]TaskLabel, 0, len(labels))
	for _, label := range labels {
		out = append(out, TaskLabelFromModel(label))
	}
	return out
}

type TaskChecklistItem struct {
	ID          uuid.UUID `json:"id"`
	TaskID      uuid.UUID `json:"task_id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Text        string    `json:"text"`
	Done        bool      `json:"done"`
	Position    int32     `json:"position"`
	CreatedAt   time.Time `json:"created_at"`
}

func TaskChecklistItemFromModel(item repository.TaskChecklistItem) TaskChecklistItem {
	return TaskChecklistItem{
		ID:          item.ID,
		TaskID:      item.TaskID,
		WorkspaceID: item.WorkspaceID,
		Text:        item.Text,
		Done:        item.Done,
		Position:    item.Position,
		CreatedAt:   item.CreatedAt.Time,
	}
}

type TaskComment struct {
	ID          uuid.UUID `json:"id"`
	TaskID      uuid.UUID `json:"task_id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Body        string    `json:"body"`
	CreatedByID uuid.UUID `json:"created_by_id"`
	Deleted     bool      `json:"deleted"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	UserName    string    `json:"user_name"`
	UserAvatar  string    `json:"user_avatar"`
}

func TaskCommentFromRow(row repository.ListTaskCommentsRow) TaskComment {
	return TaskComment{
		ID:          row.ID,
		TaskID:      row.TaskID,
		WorkspaceID: row.WorkspaceID,
		Body:        row.Body,
		CreatedByID: row.CreatedByID,
		Deleted:     row.Deleted,
		CreatedAt:   row.CreatedAt.Time,
		UpdatedAt:   row.UpdatedAt.Time,
		UserName:    row.UserName,
		UserAvatar:  row.UserAvatar,
	}
}

type TaskAttachment struct {
	ID          uuid.UUID `json:"id"`
	TaskID      uuid.UUID `json:"task_id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Name        string    `json:"name"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	AssetID     uuid.UUID `json:"asset_id"`
	CreatedByID uuid.UUID `json:"created_by_id"`
	CreatedAt   time.Time `json:"created_at"`
}

func TaskAttachmentFromModel(attachment repository.TaskAttachment) TaskAttachment {
	return TaskAttachment{
		ID:          attachment.ID,
		TaskID:      attachment.TaskID,
		WorkspaceID: attachment.WorkspaceID,
		Name:        attachment.Name,
		ContentType: attachment.ContentType,
		Size:        attachment.Size,
		AssetID:     attachment.AssetID,
		CreatedByID: attachment.CreatedByID,
		CreatedAt:   attachment.CreatedAt.Time,
	}
}

// TaskListItem is one task-list row: the task plus assignees, labels and subtask count from the list query.
type TaskListItem struct {
	ID           uuid.UUID      `json:"id"`
	WorkspaceID  uuid.UUID      `json:"workspace_id"`
	ProjectID    *string        `json:"project_id"`
	ParentID     *string        `json:"parent_id"`
	Title        string         `json:"title"`
	Description  string         `json:"description"`
	Status       string         `json:"status"`
	Priority     int16          `json:"priority"`
	DueDate      *time.Time     `json:"due_date"`
	SourceType   string         `json:"source_type"`
	SourceID     *string        `json:"source_id"`
	CreatedByID  uuid.UUID      `json:"created_by_id"`
	UpdatedByID  *string        `json:"updated_by_id"`
	Deleted      bool           `json:"deleted"`
	CreatedAt    time.Time      `json:"created_at"`
	UpdatedAt    time.Time      `json:"updated_at"`
	Assignees    []TaskAssignee `json:"assignees"`
	Labels       []TaskLabel    `json:"labels"`
	SubtaskCount int64          `json:"subtask_count"`
}

func TaskListItemFromModel(task repository.Task) TaskListItem {
	base := TaskFromModel(task)
	return TaskListItem{
		ID:           base.ID,
		WorkspaceID:  base.WorkspaceID,
		ProjectID:    base.ProjectID,
		ParentID:     base.ParentID,
		Title:        base.Title,
		Description:  base.Description,
		Status:       base.Status,
		Priority:     base.Priority,
		DueDate:      base.DueDate,
		SourceType:   base.SourceType,
		SourceID:     base.SourceID,
		CreatedByID:  base.CreatedByID,
		UpdatedByID:  base.UpdatedByID,
		Deleted:      base.Deleted,
		CreatedAt:    base.CreatedAt,
		UpdatedAt:    base.UpdatedAt,
		Assignees:    []TaskAssignee{},
		Labels:       []TaskLabel{},
		SubtaskCount: 0,
	}
}

// TaskDetail is the full task document: the task plus every related collection; subtasks are plain task rows.
type TaskDetail struct {
	ID          uuid.UUID           `json:"id"`
	WorkspaceID uuid.UUID           `json:"workspace_id"`
	ProjectID   *string             `json:"project_id"`
	ParentID    *string             `json:"parent_id"`
	Title       string              `json:"title"`
	Description string              `json:"description"`
	Status      string              `json:"status"`
	Priority    int16               `json:"priority"`
	DueDate     *time.Time          `json:"due_date"`
	SourceType  string              `json:"source_type"`
	SourceID    *string             `json:"source_id"`
	CreatedByID uuid.UUID           `json:"created_by_id"`
	UpdatedByID *string             `json:"updated_by_id"`
	Deleted     bool                `json:"deleted"`
	CreatedAt   time.Time           `json:"created_at"`
	UpdatedAt   time.Time           `json:"updated_at"`
	Assignees   []TaskAssignee      `json:"assignees"`
	Labels      []TaskLabel         `json:"labels"`
	Checklist   []TaskChecklistItem `json:"checklist"`
	Comments    []TaskComment       `json:"comments"`
	Attachments []TaskAttachment    `json:"attachments"`
	Subtasks    []Task              `json:"subtasks"`
}

func TaskDetailFromModel(task repository.Task) TaskDetail {
	base := TaskFromModel(task)
	return TaskDetail{
		ID:          base.ID,
		WorkspaceID: base.WorkspaceID,
		ProjectID:   base.ProjectID,
		ParentID:    base.ParentID,
		Title:       base.Title,
		Description: base.Description,
		Status:      base.Status,
		Priority:    base.Priority,
		DueDate:     base.DueDate,
		SourceType:  base.SourceType,
		SourceID:    base.SourceID,
		CreatedByID: base.CreatedByID,
		UpdatedByID: base.UpdatedByID,
		Deleted:     base.Deleted,
		CreatedAt:   base.CreatedAt,
		UpdatedAt:   base.UpdatedAt,
		Assignees:   []TaskAssignee{},
		Labels:      []TaskLabel{},
		Checklist:   []TaskChecklistItem{},
		Comments:    []TaskComment{},
		Attachments: []TaskAttachment{},
		Subtasks:    []Task{},
	}
}

type AddTaskCommentReqBody struct {
	Body string `json:"body" validate:"required"`
}

type UpdateTaskReqBody struct {
	ID          uuid.UUID   `json:"id" validate:"required"`
	Title       string      `json:"title" validate:"required"`
	Description string      `json:"description"`
	Status      string      `json:"status"`
	Priority    int16       `json:"priority"`
	DueDate     *time.Time  `json:"due_date"`
	ProjectID   *uuid.UUID  `json:"project_id"`
	Assignees   []uuid.UUID `json:"assignees"`
	LabelIDs    []uuid.UUID `json:"label_ids"`
}

type UpdateTaskStatusReqBody struct {
	Status string `json:"status" validate:"required"`
}

type AddChecklistItemReqBody struct {
	Text     string `json:"text" validate:"required"`
	Position int32  `json:"position"`
}

type UpdateChecklistItemReqBody struct {
	Text     string `json:"text" validate:"required"`
	Done     bool   `json:"done"`
	Position int32  `json:"position"`
}

type ImportTasksReqBody struct {
	CSV string `json:"csv" validate:"required"`
}

type CreateTaskLabelReqBody struct {
	Name  string `json:"name" validate:"required"`
	Color string `json:"color"`
}

type DeleteTaskLabelReqBody struct {
	ID uuid.UUID `json:"id" validate:"required"`
}

// CreateTaskAttachmentUploadReqBody reserves an asset for a task attachment.
type CreateTaskAttachmentUploadReqBody struct {
	Name        string `json:"name" validate:"required,max=255"`
	ContentType string `json:"content_type" validate:"max=150"`
	Size        int64  `json:"size" validate:"required,gt=0"`
}

type CreateTaskAttachmentReqBody struct {
	AssetID uuid.UUID `json:"asset_id" validate:"required"`
}

type CreateSavedViewReqBody struct {
	Name    string `json:"name" validate:"required"`
	Filters string `json:"filters"`
}

type DeleteSavedViewReqBody struct {
	ID uuid.UUID `json:"id" validate:"required"`
}

type BulkTaskReqBody struct {
	IDs       []uuid.UUID `json:"ids" validate:"required"`
	Action    string      `json:"action" validate:"required"`
	Status    string      `json:"status"`
	Priority  int16       `json:"priority"`
	ProjectID *uuid.UUID  `json:"project_id"`
}

type BulkDeleteTasksReqBody struct {
	IDs []uuid.UUID `json:"ids" validate:"required"`
}
