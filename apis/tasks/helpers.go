package tasks

import (
	"context"
	"strings"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const create_task = "create_task"
const update_task = "update_task"
const delete_task = "delete_task"
const task_attachment = "task_attachment"

const maxTaskTitleLength = 200
const maxChecklistTextLength = 500

var taskStatuses = []string{"todo", "in_progress", "done", "canceled"}

func normalizeTaskTitle(title string) (string, bool) {
	title = strings.TrimSpace(title)
	if title == "" || len([]rune(title)) > maxTaskTitleLength {
		return "", false
	}
	return title, true
}

func normalizeTaskStatus(status string) (string, bool) {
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

func normalizeTaskPriority(priority int16) (int16, bool) {
	if priority < 0 || priority > 4 {
		return 0, false
	}
	return priority, true
}

func toPgUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil || *id == uuid.Nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}

// taskTriggerPayload is the data a task workflow trigger exposes.
func taskTriggerPayload(event string, task repository.Task, assignees []uuid.UUID) repository.WorkflowTriggerConfig {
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

func toPgText(value *string) *string {
	if value == nil || *value == "" {
		return nil
	}
	return value
}

func toPgTimestamptz(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}

type taskAssigneeView struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Avatar string    `json:"avatar"`
}

type taskCommentView struct {
	repository.TaskComment
	UserName   string `json:"user_name"`
	UserAvatar string `json:"user_avatar"`
}

type taskListItem struct {
	repository.Task
	Assignees    []taskAssigneeView     `json:"assignees"`
	Labels       []repository.TaskLabel `json:"labels"`
	SubtaskCount int64                  `json:"subtask_count"`
}

type taskDetail struct {
	repository.Task
	Assignees   []taskAssigneeView             `json:"assignees"`
	Labels      []repository.TaskLabel         `json:"labels"`
	Checklist   []repository.TaskChecklistItem `json:"checklist"`
	Comments    []taskCommentView              `json:"comments"`
	Attachments []repository.TaskAttachment    `json:"attachments"`
	Subtasks    []repository.Task              `json:"subtasks"`
}

func loadTaskDetail(ctx context.Context, queries *repository.Queries, task repository.Task) (taskDetail, error) {
	detail := taskDetail{Task: task, Assignees: []taskAssigneeView{}, Labels: []repository.TaskLabel{}, Checklist: []repository.TaskChecklistItem{}, Comments: []taskCommentView{}, Attachments: []repository.TaskAttachment{}, Subtasks: []repository.Task{}}

	assignees, err := queries.ListTaskAssignees(ctx, repository.ListTaskAssigneesParams{TaskID: task.ID, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	for _, assignee := range assignees {
		detail.Assignees = append(detail.Assignees, taskAssigneeView{ID: assignee.ID, Name: assignee.Name, Email: assignee.Email, Avatar: assignee.Avatar})
	}

	labels, err := queries.ListTaskLabelsForTask(ctx, repository.ListTaskLabelsForTaskParams{TaskID: task.ID, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	// append keeps the initialized empty slice: nil would serialize as null
	detail.Labels = append(detail.Labels, labels...)

	checklist, err := queries.ListTaskChecklistItems(ctx, repository.ListTaskChecklistItemsParams{TaskID: task.ID, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	detail.Checklist = append(detail.Checklist, checklist...)

	comments, err := queries.ListTaskComments(ctx, repository.ListTaskCommentsParams{TaskID: task.ID, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	for _, comment := range comments {
		detail.Comments = append(detail.Comments, taskCommentView{
			TaskComment: repository.TaskComment{
				ID:          comment.ID,
				TaskID:      comment.TaskID,
				WorkspaceID: comment.WorkspaceID,
				Body:        comment.Body,
				CreatedByID: comment.CreatedByID,
				Deleted:     comment.Deleted,
				CreatedAt:   comment.CreatedAt,
				UpdatedAt:   comment.UpdatedAt,
			},
			UserName:   comment.UserName,
			UserAvatar: comment.UserAvatar,
		})
	}

	attachments, err := queries.ListTaskAttachments(ctx, repository.ListTaskAttachmentsParams{TaskID: task.ID, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	detail.Attachments = append(detail.Attachments, attachments...)

	subtasks, err := queries.ListSubtasks(ctx, repository.ListSubtasksParams{ParentID: pgtype.UUID{Bytes: task.ID, Valid: true}, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	detail.Subtasks = append(detail.Subtasks, subtasks...)

	return detail, nil
}

// loadTaskListItems adds the assignees and labels of one page in two queries
// instead of two per task.
func loadTaskListItems(ctx context.Context, queries *repository.Queries, workspaceId uuid.UUID, tasks []repository.Task) ([]taskListItem, error) {
	items := make([]taskListItem, 0, len(tasks))
	ids := make([]uuid.UUID, 0, len(tasks))
	for _, task := range tasks {
		items = append(items, taskListItem{Task: task, Assignees: []taskAssigneeView{}, Labels: []repository.TaskLabel{}})
		ids = append(ids, task.ID)
	}
	if len(ids) == 0 {
		return items, nil
	}

	index := make(map[uuid.UUID]int, len(ids))
	for i, id := range ids {
		index[id] = i
	}

	assignees, err := queries.ListTaskAssigneesForTasks(ctx, repository.ListTaskAssigneesForTasksParams{TaskIds: ids, WorkspaceID: workspaceId})
	if err != nil {
		return items, err
	}
	for _, assignee := range assignees {
		i := index[assignee.TaskID]
		items[i].Assignees = append(items[i].Assignees, taskAssigneeView{ID: assignee.ID, Name: assignee.Name, Email: assignee.Email, Avatar: assignee.Avatar})
	}

	labels, err := queries.ListTaskLabelRelationsForWorkspace(ctx, workspaceId)
	if err != nil {
		return items, err
	}
	for _, label := range labels {
		i, ok := index[label.TaskID]
		if !ok {
			continue
		}
		items[i].Labels = append(items[i].Labels, repository.TaskLabel{ID: label.ID, WorkspaceID: workspaceId, Name: label.Name, Color: label.Color})
	}

	return items, nil
}
