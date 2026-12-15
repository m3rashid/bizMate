package tasks

import (
	"strings"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/services/notifications"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type addTaskCommentReqBody struct {
	Body string `json:"body" validate:"required"`
}

func addTaskComment(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	taskId, err := utils.StringToUuid(ctx.Params("taskId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown task"))
	}

	reqBody := addTaskCommentReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	body := strings.TrimSpace(reqBody.Body)
	if body == "" {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Comment cannot be empty"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	task, err := queries.GetTaskById(ctx.Context(), repository.GetTaskByIdParams{ID: taskId, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown task"))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	comment, err := queries.CreateTaskComment(ctx.Context(), repository.CreateTaskCommentParams{
		ID:          id,
		TaskID:      taskId,
		WorkspaceID: workspaceId,
		Body:        body,
		CreatedByID: userId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	assignees, err := queries.ListTaskAssignees(ctx.Context(), repository.ListTaskAssigneesParams{TaskID: taskId, WorkspaceID: workspaceId})
	if err == nil {
		assigneeIds := make([]uuid.UUID, 0, len(assignees))
		for _, assignee := range assignees {
			assigneeIds = append(assigneeIds, assignee.ID)
		}
		notifications.NotifyTaskComment(ctx.Context(), queries, task, userId, assigneeIds, comment.ID)
	}

	return ctx.Status(fiber.StatusCreated).JSON(utils.SendResponse(comment, i18n.ToLocalString(ctx, "Comment added successfully")))
}

func deleteTaskComment(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	taskId, err := utils.StringToUuid(ctx.Params("taskId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown task"))
	}
	commentId, err := utils.StringToUuid(ctx.Params("commentId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown comment"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := repository.New(pgConn).DeleteTaskComment(ctx.Context(), repository.DeleteTaskCommentParams{
		ID:          commentId,
		TaskID:      taskId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Comment deleted successfully")))
}
