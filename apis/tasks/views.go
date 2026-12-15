package tasks

import (
	taskservice "bizMate/services/tasks"
	"encoding/json"
	"strings"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxSavedViewFiltersLength = 4000

type createSavedViewReqBody struct {
	Name    string `json:"name" validate:"required"`
	Filters string `json:"filters"`
}

type deleteSavedViewReqBody struct {
	ID uuid.UUID `json:"id" validate:"required"`
}

type bulkTaskReqBody struct {
	IDs       []uuid.UUID `json:"ids" validate:"required"`
	Action    string      `json:"action" validate:"required"`
	Status    string      `json:"status"`
	Priority  int16       `json:"priority"`
	ProjectID *uuid.UUID  `json:"project_id"`
}

func listSavedViews(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	views, err := repository.New(pgConn).ListTaskSavedViews(ctx.Context(), repository.ListTaskSavedViewsParams{UserID: userId, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(views, i18n.ToLocalString(ctx, "Saved views fetched successfully")))
}

func createSavedView(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := createSavedViewReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	name := strings.TrimSpace(reqBody.Name)
	if name == "" || len([]rune(name)) > 100 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid view name"))
	}
	filters, ok := normalizeSavedViewFilters(reqBody.Filters)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid view filters"))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	view, err := repository.New(pgConn).CreateTaskSavedView(ctx.Context(), repository.CreateTaskSavedViewParams{
		ID:          id,
		WorkspaceID: workspaceId,
		UserID:      userId,
		Name:        name,
		Filters:     filters,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusCreated).JSON(utils.SendResponse(view, i18n.ToLocalString(ctx, "Saved view created successfully")))
}

func deleteSavedView(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := deleteSavedViewReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := repository.New(pgConn).DeleteTaskSavedView(ctx.Context(), repository.DeleteTaskSavedViewParams{
		ID:          reqBody.ID,
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "Saved view deleted successfully")))
}

func bulkUpdateTasks(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := bulkTaskReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if len(reqBody.IDs) == 0 || len(reqBody.IDs) > 100 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Select between 1 and 100 tasks"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	var affected int64
	switch reqBody.Action {
	case "status":
		status, ok := taskservice.NormalizeTaskStatus(reqBody.Status)
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task status"))
		}
		affected, err = queries.BulkUpdateTaskStatus(ctx.Context(), repository.BulkUpdateTaskStatusParams{
			Column1:     reqBody.IDs,
			WorkspaceID: workspaceId,
			Status:      status,
			UpdatedByID: pgtype.UUID{Bytes: userId, Valid: true},
		})
	case "priority":
		priority, ok := taskservice.NormalizeTaskPriority(reqBody.Priority)
		if !ok {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid task priority"))
		}
		affected, err = queries.BulkUpdateTaskPriority(ctx.Context(), repository.BulkUpdateTaskPriorityParams{
			Column1:     reqBody.IDs,
			WorkspaceID: workspaceId,
			Priority:    priority,
			UpdatedByID: pgtype.UUID{Bytes: userId, Valid: true},
		})
	case "project":
		affected, err = queries.BulkUpdateTaskProject(ctx.Context(), repository.BulkUpdateTaskProjectParams{
			Column1:     reqBody.IDs,
			WorkspaceID: workspaceId,
			ProjectID:   taskservice.ToPgUUID(reqBody.ProjectID),
			UpdatedByID: pgtype.UUID{Bytes: userId, Valid: true},
		})
	default:
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown bulk action"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(affected, i18n.ToLocalString(ctx, "Tasks updated successfully")))
}

type bulkDeleteTasksReqBody struct {
	IDs []uuid.UUID `json:"ids" validate:"required"`
}

func bulkDeleteTasks(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := bulkDeleteTasksReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if len(reqBody.IDs) == 0 || len(reqBody.IDs) > 100 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Select between 1 and 100 tasks"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	affected, err := repository.New(pgConn).BulkDeleteTasks(ctx.Context(), repository.BulkDeleteTasksParams{
		Column1:     reqBody.IDs,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(affected, i18n.ToLocalString(ctx, "Tasks deleted successfully")))
}

// normalizeSavedViewFilters keeps a stored view a valid JSON object string.
func normalizeSavedViewFilters(raw string) (string, bool) {
	filters := strings.TrimSpace(raw)
	if filters == "" {
		filters = "{}"
	}
	if len(filters) > maxSavedViewFiltersLength || !json.Valid([]byte(filters)) {
		return "", false
	}
	return filters, true
}
