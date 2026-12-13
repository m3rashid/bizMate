package tasks

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"bizMate/apis/notifications"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"bizMate/workflow"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type createTaskReqBody struct {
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

	reqBody := createTaskReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	title, ok := normalizeTaskTitle(reqBody.Title)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task title"))
	}
	status, ok := normalizeTaskStatus(reqBody.Status)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task status"))
	}
	priority, ok := normalizeTaskPriority(reqBody.Priority)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task priority"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	if reqBody.ParentID != nil {
		if _, err := queries.GetTaskById(ctx.Context(), repository.GetTaskByIdParams{ID: *reqBody.ParentID, WorkspaceID: workspaceId}); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown parent task"))
		}
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	sourceType := strings.TrimSpace(reqBody.SourceType)
	if sourceType == "" {
		sourceType = "manual"
	}

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	created, err := txQueries.CreateTask(ctx.Context(), repository.CreateTaskParams{
		ID:          id,
		WorkspaceID: workspaceId,
		ProjectID:   toPgUUID(reqBody.ProjectID),
		ParentID:    toPgUUID(reqBody.ParentID),
		Title:       title,
		Description: reqBody.Description,
		Status:      status,
		Priority:    priority,
		DueDate:     toPgTimestamptz(reqBody.DueDate),
		SourceType:  sourceType,
		SourceID:    toPgText(reqBody.SourceID),
		CreatedByID: userId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err := replaceTaskAssignees(ctx, txQueries, id, workspaceId, reqBody.Assignees); err != nil {
		return err
	}
	if err := replaceTaskLabels(ctx, txQueries, id, workspaceId, reqBody.LabelIDs); err != nil {
		return err
	}

	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// tell each newly assigned member; the task is already saved
	notifications.NotifyTaskAssigned(ctx.Context(), queries, created, userId, reqBody.Assignees)
	go workflow.Dispatch(context.Background(), workspaceId, workflow.TriggerTask, taskTriggerPayload("created", created, reqBody.Assignees), "task_created:"+created.ID.String())

	detail, err := loadTaskDetail(ctx.Context(), queries, created)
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

	title, ok := normalizeTaskTitle(reqBody.Title)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task title"))
	}
	status, ok := normalizeTaskStatus(reqBody.Status)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task status"))
	}
	priority, ok := normalizeTaskPriority(reqBody.Priority)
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

	dueDate := toPgTimestamptz(reqBody.DueDate)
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
		ProjectID:   toPgUUID(reqBody.ProjectID),
		UpdatedByID: toPgUUID(&userId),
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if dueDateChanged {
		// a moved deadline deserves fresh due-soon/overdue notices
		if err := txQueries.DeleteTaskReminders(ctx.Context(), existing.ID); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	}

	if err := replaceTaskAssignees(ctx, txQueries, existing.ID, workspaceId, reqBody.Assignees); err != nil {
		return err
	}
	if err := replaceTaskLabels(ctx, txQueries, existing.ID, workspaceId, reqBody.LabelIDs); err != nil {
		return err
	}

	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	updated, err := queries.GetTaskById(ctx.Context(), repository.GetTaskByIdParams{ID: existing.ID, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	notifications.NotifyTaskAssigned(ctx.Context(), queries, updated, userId, newlyAssigned)
	go workflow.Dispatch(context.Background(), workspaceId, workflow.TriggerTask, taskTriggerPayload("updated", updated, reqBody.Assignees), fmt.Sprintf("task_updated:%s:%d", updated.ID, updated.UpdatedAt.Time.UnixNano()))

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
	status, ok := normalizeTaskStatus(reqBody.Status)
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
		UpdatedByID: toPgUUID(&userId),
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	go workflow.Dispatch(context.Background(), workspaceId, workflow.TriggerTask, repository.WorkflowTriggerConfig{
		"event":        "status_changed",
		"task_id":      taskId.String(),
		"status":       status,
		"workspace_id": workspaceId.String(),
	}, "task_status:"+taskId.String()+":"+status)

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Task updated successfully")))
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

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Task deleted successfully")))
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

	pgRes := utils.PaginationResponse[taskListItem]{}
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
		PageOffset:  (pgRes.CurrentPage - 1) * pgRes.Limit,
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

func replaceTaskAssignees(ctx *fiber.Ctx, queries *repository.Queries, taskId uuid.UUID, workspaceId uuid.UUID, assignees []uuid.UUID) error {
	if err := queries.RemoveAllTaskAssignees(ctx.Context(), repository.RemoveAllTaskAssigneesParams{TaskID: taskId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	for _, assignee := range assignees {
		if err := queries.AddTaskAssignee(ctx.Context(), repository.AddTaskAssigneeParams{TaskID: taskId, UserID: assignee, WorkspaceID: workspaceId}); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown assignee"))
		}
	}
	return nil
}

func replaceTaskLabels(ctx *fiber.Ctx, queries *repository.Queries, taskId uuid.UUID, workspaceId uuid.UUID, labelIds []uuid.UUID) error {
	if err := queries.RemoveAllTaskLabels(ctx.Context(), repository.RemoveAllTaskLabelsParams{TaskID: taskId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	for _, labelId := range labelIds {
		if err := queries.AddTaskLabel(ctx.Context(), repository.AddTaskLabelParams{TaskID: taskId, LabelID: labelId, WorkspaceID: workspaceId}); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown label"))
		}
	}
	return nil
}
