package tasks

import (
	"context"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxChecklistTextLength = 500

const create_task = "create_task"
const update_task = "update_task"
const delete_task = "delete_task"
const task_attachment = "task_attachment"

func loadTaskDetail(ctx context.Context, queries *repository.Queries, task repository.Task) (contracts.TaskDetail, error) {
	detail := contracts.TaskDetailFromModel(task)

	assignees, err := queries.ListTaskAssignees(ctx, repository.ListTaskAssigneesParams{TaskID: task.ID, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	for _, assignee := range assignees {
		detail.Assignees = append(detail.Assignees, contracts.TaskAssigneeFromUser(assignee.ID, assignee.Name, assignee.Email, assignee.Avatar))
	}

	labels, err := queries.ListTaskLabelsForTask(ctx, repository.ListTaskLabelsForTaskParams{TaskID: task.ID, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	// append keeps the initialized empty slice: nil would serialize as null
	detail.Labels = append(detail.Labels, contracts.TaskLabelsFromModels(labels)...)

	checklist, err := queries.ListTaskChecklistItems(ctx, repository.ListTaskChecklistItemsParams{TaskID: task.ID, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	for _, item := range checklist {
		detail.Checklist = append(detail.Checklist, contracts.TaskChecklistItemFromModel(item))
	}

	comments, err := queries.ListTaskComments(ctx, repository.ListTaskCommentsParams{TaskID: task.ID, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	for _, comment := range comments {
		detail.Comments = append(detail.Comments, contracts.TaskCommentFromRow(comment))
	}

	attachments, err := queries.ListTaskAttachments(ctx, repository.ListTaskAttachmentsParams{TaskID: task.ID, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	for _, attachment := range attachments {
		detail.Attachments = append(detail.Attachments, contracts.TaskAttachmentFromModel(attachment))
	}

	subtasks, err := queries.ListSubtasks(ctx, repository.ListSubtasksParams{ParentID: pgtype.UUID{Bytes: task.ID, Valid: true}, WorkspaceID: task.WorkspaceID})
	if err != nil {
		return detail, err
	}
	detail.Subtasks = append(detail.Subtasks, contracts.TasksFromModels(subtasks)...)

	return detail, nil
}

// loadTaskListItems adds assignees and labels for a page in two queries instead of two per task.
func loadTaskListItems(ctx context.Context, queries *repository.Queries, workspaceId uuid.UUID, tasks []repository.Task) ([]contracts.TaskListItem, error) {
	items := make([]contracts.TaskListItem, 0, len(tasks))
	ids := make([]uuid.UUID, 0, len(tasks))
	for _, task := range tasks {
		items = append(items, contracts.TaskListItemFromModel(task))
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
		items[i].Assignees = append(items[i].Assignees, contracts.TaskAssigneeFromUser(assignee.ID, assignee.Name, assignee.Email, assignee.Avatar))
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
		items[i].Labels = append(items[i].Labels, contracts.TaskLabelFromModel(repository.TaskLabel{ID: label.ID, WorkspaceID: workspaceId, Name: label.Name, Color: label.Color}))
	}

	return items, nil
}
