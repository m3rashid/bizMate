package tasks

import (
	taskservice "bizMate/services/tasks"
	"errors"
	"strings"
	"time"

	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func Setup(initialRoute string, app *fiber.App) {
	app.Get(
		initialRoute+"/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelRead),
		paginateTasks,
	)

	app.Get(
		initialRoute+"/one/:taskId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelRead),
		getTask,
	)

	app.Get(
		initialRoute+"/labels/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelRead),
		listTaskLabels,
	)

	app.Get(
		initialRoute+"/meta/members",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelRead),
		listTaskMemberOptions,
	)

	app.Get(
		initialRoute+"/views/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelRead),
		listSavedViews,
	)

	app.Post(
		initialRoute+"/views/create",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelRead),
		createSavedView,
	)

	app.Post(
		initialRoute+"/views/delete",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelRead),
		deleteSavedView,
	)

	app.Post(
		initialRoute+"/bulk",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		bulkUpdateTasks,
	)

	app.Post(
		initialRoute+"/bulk-delete",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelDelete),
		bulkDeleteTasks,
	)

	app.Get(
		initialRoute+"/export",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelExport),
		exportTasks,
	)

	app.Post(
		initialRoute+"/import",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelCreate),
		importTasks,
	)

	app.Post(
		initialRoute+"/create",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelCreate),
		createTask,
	)

	app.Post(
		initialRoute+"/update",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		updateTask,
	)

	app.Post(
		initialRoute+"/delete/:taskId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelDelete),
		deleteTask,
	)

	app.Post(
		initialRoute+"/labels/create",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		createTaskLabel,
	)

	app.Post(
		initialRoute+"/labels/delete",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		deleteTaskLabel,
	)

	app.Post(
		initialRoute+"/:taskId/status",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		updateTaskStatus,
	)

	app.Post(
		initialRoute+"/:taskId/comments",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		addTaskComment,
	)

	app.Post(
		initialRoute+"/:taskId/comments/:commentId/delete",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		deleteTaskComment,
	)

	app.Post(
		initialRoute+"/:taskId/checklist",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		addChecklistItem,
	)

	app.Post(
		initialRoute+"/:taskId/checklist/:itemId/update",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		updateChecklistItem,
	)

	app.Post(
		initialRoute+"/:taskId/checklist/:itemId/delete",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		deleteChecklistItem,
	)

	app.Post(
		initialRoute+"/:taskId/attachments/upload-url",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		createTaskAttachmentUploadUrl,
	)

	app.Post(
		initialRoute+"/:taskId/attachments",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		uploadTaskAttachment,
	)

	app.Get(
		initialRoute+"/:taskId/attachments/:attachmentId/download",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelRead),
		downloadTaskAttachment,
	)

	app.Get(
		initialRoute+"/:taskId/attachments/:attachmentId/thumbnail",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelRead),
		downloadTaskAttachmentThumbnail,
	)

	app.Post(
		initialRoute+"/:taskId/attachments/:attachmentId/delete",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.TaskObjectType, repository.PermissionLevelUpdate),
		deleteTaskAttachmentHandler,
	)
}

// taskFilters are the optional list filters shared by the list and count query.
type taskFilters struct {
	ProjectID  pgtype.UUID
	Status     *string
	AssigneeID pgtype.UUID
	LabelID    pgtype.UUID
	Search     *string
	DueFrom    pgtype.Timestamptz
	DueTo      pgtype.Timestamptz
}

func taskFiltersFromQuery(ctx *fiber.Ctx, currentUserId uuid.UUID) taskFilters {
	filters := taskFilters{}

	if id, err := uuid.Parse(ctx.Query("project_id")); err == nil {
		filters.ProjectID = pgtype.UUID{Bytes: id, Valid: true}
	}
	if raw := ctx.Query("status"); raw != "" {
		if status, ok := taskservice.NormalizeTaskStatus(raw); ok {
			filters.Status = &status
		}
	}
	assignee := ctx.Query("assignee_id")
	if assignee == "me" {
		filters.AssigneeID = pgtype.UUID{Bytes: currentUserId, Valid: true}
	} else if id, err := uuid.Parse(assignee); err == nil {
		filters.AssigneeID = pgtype.UUID{Bytes: id, Valid: true}
	}
	if id, err := uuid.Parse(ctx.Query("label_id")); err == nil {
		filters.LabelID = pgtype.UUID{Bytes: id, Valid: true}
	}
	if search := strings.TrimSpace(ctx.Query("search")); search != "" {
		filters.Search = &search
	}
	if dueFrom, err := parseTaskDate(ctx.Query("due_from"), false); err == nil {
		filters.DueFrom = dueFrom
	}
	if dueTo, err := parseTaskDate(ctx.Query("due_to"), true); err == nil {
		filters.DueTo = dueTo
	}
	return filters
}

// parseTaskDate accepts RFC3339 or YYYY-MM-DD. A date-only upper bound covers
// the whole day instead of stopping at midnight.
func parseTaskDate(raw string, isUpperBound bool) (pgtype.Timestamptz, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return pgtype.Timestamptz{}, nil
	}
	if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
		return pgtype.Timestamptz{Time: parsed, Valid: true}, nil
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return pgtype.Timestamptz{}, errors.New("invalid date")
	}
	if isUpperBound {
		parsed = parsed.Add(24*time.Hour - time.Nanosecond)
	}
	return pgtype.Timestamptz{Time: parsed, Valid: true}, nil
}
