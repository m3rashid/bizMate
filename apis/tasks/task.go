package tasks

import (
	permissionservice "bizMate/services/permissions"
	taskservice "bizMate/services/tasks"
	"context"
	"errors"
	"fmt"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/services/notifications"
	"bizMate/utils"
	"bizMate/workflow"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type updateTaskReqBody struct {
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

type updateTaskStatusReqBody struct {
	Status string `json:"status" validate:"required"`
}

func createTask(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	input := taskservice.CreateInput{}
	if err := utils.ParseBodyAndValidate(ctx, &input); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	created, err := taskservice.Create(ctx.Context(), permissionservice.Actor{UserID: userId, WorkspaceID: workspaceId}, input)
	if err != nil {
		switch {
		case errors.Is(err, taskservice.ErrInvalidTitle):
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task title"))
		case errors.Is(err, taskservice.ErrInvalidStatus):
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task status"))
		case errors.Is(err, taskservice.ErrInvalidPriority):
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task priority"))
		case errors.Is(err, taskservice.ErrUnknownParent):
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown parent task"))
		case errors.Is(err, taskservice.ErrUnknownAssignee):
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown assignee"))
		case errors.Is(err, taskservice.ErrUnknownLabel):
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown label"))
		default:
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	detail, err := loadTaskDetail(ctx.Context(), repository.New(pgConn), created)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusCreated).JSON(utils.SendResponse(detail, i18n.ToLocalString(ctx, "Task created successfully")))
}

func updateTask(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := updateTaskReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	title, ok := taskservice.NormalizeTaskTitle(reqBody.Title)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task title"))
	}
	status, ok := taskservice.NormalizeTaskStatus(reqBody.Status)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task status"))
	}
	priority, ok := taskservice.NormalizeTaskPriority(reqBody.Priority)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task priority"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	existing, err := queries.GetTaskById(ctx.Context(), repository.GetTaskByIdParams{ID: reqBody.ID, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown task"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	existingAssignees, err := queries.ListTaskAssignees(ctx.Context(), repository.ListTaskAssigneesParams{TaskID: existing.ID, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	alreadyAssigned := make(map[uuid.UUID]bool, len(existingAssignees))
	for _, assignee := range existingAssignees {
		alreadyAssigned[assignee.ID] = true
	}
	newlyAssigned := make([]uuid.UUID, 0, len(reqBody.Assignees))
	for _, assignee := range reqBody.Assignees {
		if !alreadyAssigned[assignee] {
			newlyAssigned = append(newlyAssigned, assignee)
		}
	}

	dueDate := taskservice.ToPgTimestamptz(reqBody.DueDate)
	dueDateChanged := existing.DueDate.Valid != dueDate.Valid || (dueDate.Valid && !existing.DueDate.Time.Equal(dueDate.Time))

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	if err := txQueries.UpdateTask(ctx.Context(), repository.UpdateTaskParams{
		ID:          existing.ID,
		WorkspaceID: workspaceId,
		Title:       title,
		Description: reqBody.Description,
		Status:      status,
		Priority:    priority,
		DueDate:     dueDate,
		ProjectID:   taskservice.ToPgUUID(reqBody.ProjectID),
		UpdatedByID: taskservice.ToPgUUID(&userId),
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if dueDateChanged {
		// a moved deadline deserves fresh due-soon/overdue notices
		if err := txQueries.DeleteTaskReminders(ctx.Context(), existing.ID); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	}

	if err := taskservice.ReplaceTaskAssignees(ctx.Context(), txQueries, existing.ID, workspaceId, reqBody.Assignees); err != nil {
		if errors.Is(err, taskservice.ErrUnknownAssignee) {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown assignee"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := taskservice.ReplaceTaskLabels(ctx.Context(), txQueries, existing.ID, workspaceId, reqBody.LabelIDs); err != nil {
		if errors.Is(err, taskservice.ErrUnknownLabel) {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown label"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	updated, err := queries.GetTaskById(ctx.Context(), repository.GetTaskByIdParams{ID: existing.ID, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	notifications.NotifyTaskAssigned(ctx.Context(), queries, updated, userId, newlyAssigned)
	go workflow.Dispatch(context.Background(), workspaceId, workflow.TriggerTask, taskservice.TaskTriggerPayload("updated", updated, reqBody.Assignees), fmt.Sprintf("task_updated:%s:%d", updated.ID, updated.UpdatedAt.Time.UnixNano()))

	detail, err := loadTaskDetail(ctx.Context(), queries, updated)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(detail, i18n.ToLocalString(ctx, "Task updated successfully")))
}

func updateTaskStatus(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	taskId, err := utils.StringToUuid(ctx.Params("taskId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown task"))
	}

	reqBody := updateTaskStatusReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	status, ok := taskservice.NormalizeTaskStatus(reqBody.Status)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task status"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if err := queries.UpdateTaskStatus(ctx.Context(), repository.UpdateTaskStatusParams{
		ID:          taskId,
		WorkspaceID: workspaceId,
		Status:      status,
		UpdatedByID: taskservice.ToPgUUID(&userId),
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	go workflow.Dispatch(context.Background(), workspaceId, workflow.TriggerTask, repository.WorkflowTriggerConfig{
		"event":        "status_changed",
		"task_id":      taskId.String(),
		"status":       status,
		"workspace_id": workspaceId.String(),
	}, "task_status:"+taskId.String()+":"+status)

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Task updated successfully")))
}

func deleteTask(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	taskId, err := utils.StringToUuid(ctx.Params("taskId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown task"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	if _, err := queries.GetTaskById(ctx.Context(), repository.GetTaskByIdParams{ID: taskId, WorkspaceID: workspaceId}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown task"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err := queries.DeleteTask(ctx.Context(), repository.DeleteTaskParams{ID: taskId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// attachments are files outside Postgres: remove them with the task
	attachments, err := queries.ListTaskAttachments(ctx.Context(), repository.ListTaskAttachmentsParams{TaskID: taskId, WorkspaceID: workspaceId})
	if err == nil && len(attachments) > 0 {
		deleteTaskAttachmentFiles(ctx, queries, workspaceId, attachments)
		for _, attachment := range attachments {
			_ = queries.DeleteTaskAttachment(ctx.Context(), repository.DeleteTaskAttachmentParams{ID: attachment.ID, TaskID: taskId, WorkspaceID: workspaceId})
		}
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Task deleted successfully")))
}

func getTask(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	taskId, err := utils.StringToUuid(ctx.Params("taskId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown task"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	task, err := queries.GetTaskById(ctx.Context(), repository.GetTaskByIdParams{ID: taskId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown task"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	detail, err := loadTaskDetail(ctx.Context(), queries, task)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(detail, i18n.ToLocalString(ctx, "Task fetched successfully")))
}

func paginateTasks(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	params := taskFiltersFromQuery(ctx, userId)

	pgRes := utils.PaginationResponse[contracts.TaskListItem]{}
	if err := pgRes.ParseQuery(ctx, 100); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	total, err := queries.CountTasks(ctx.Context(), repository.CountTasksParams{
		WorkspaceID: workspaceId,
		ProjectID:   params.ProjectID,
		Status:      params.Status,
		AssigneeID:  params.AssigneeID,
		LabelID:     params.LabelID,
		Search:      params.Search,
		DueFrom:     params.DueFrom,
		DueTo:       params.DueTo,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	tasks, err := queries.ListTasks(ctx.Context(), repository.ListTasksParams{
		WorkspaceID: workspaceId,
		PageLimit:   pgRes.Limit,
		PageOffset:  (pgRes.Page - 1) * pgRes.Limit,
		ProjectID:   params.ProjectID,
		Status:      params.Status,
		AssigneeID:  params.AssigneeID,
		LabelID:     params.LabelID,
		Search:      params.Search,
		DueFrom:     params.DueFrom,
		DueTo:       params.DueTo,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	items, err := loadTaskListItems(ctx.Context(), queries, workspaceId, tasks)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	pgRes.Docs = items
	pgRes.TotalDocs = total
	pgRes.BuildPaginationResponse()

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(pgRes, i18n.ToLocalString(ctx, "Tasks fetched successfully")))
}
