package tasks

import (
	"errors"
	"io"
	"path/filepath"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/mongo"
)

// maxTaskAttachmentSize matches Fiber's default 4MB request body limit.
const maxTaskAttachmentSize = 4 * 1024 * 1024

func uploadTaskAttachment(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	taskId, err := utils.StringToUuid(ctx.Params("taskId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown task"))
	}

	file, err := ctx.FormFile("file")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "File is required"))
	}
	if file.Size <= 0 || file.Size > maxTaskAttachmentSize {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, i18n.ToLocalString(ctx, "File is too large"))
	}

	reader, err := file.Open()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer reader.Close()

	data, err := io.ReadAll(io.LimitReader(reader, maxTaskAttachmentSize+1))
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if len(data) > maxTaskAttachmentSize {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, i18n.ToLocalString(ctx, "File is too large"))
	}

	contentType := file.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetTaskById(ctx.Context(), repository.GetTaskByIdParams{ID: taskId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown task"))
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	fileId, err := repository.CreateTaskFile(ctx.Context(), mongoDb, workspaceId, taskId, data)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		_ = repository.DeleteTaskFile(ctx.Context(), mongoDb, workspaceId, fileId)
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	attachment, err := queries.CreateTaskAttachment(ctx.Context(), repository.CreateTaskAttachmentParams{
		ID:          id,
		TaskID:      taskId,
		WorkspaceID: workspaceId,
		Name:        utils.SafeFileName(file.Filename),
		ContentType: contentType,
		Size:        int64(len(data)),
		FileID:      fileId.Hex(),
		CreatedByID: userId,
	})
	if err != nil {
		_ = repository.DeleteTaskFile(ctx.Context(), mongoDb, workspaceId, fileId)
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusCreated).JSON(utils.SendResponse(attachment, i18n.ToLocalString(ctx, "File uploaded successfully")))
}

func downloadTaskAttachment(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	taskId, attachmentId, err := taskAndAttachmentIds(ctx)
	if err != nil {
		return err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	attachment, err := repository.New(pgConn).GetTaskAttachment(ctx.Context(), repository.GetTaskAttachmentParams{ID: attachmentId, WorkspaceID: workspaceId})
	if err != nil || attachment.TaskID != taskId {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
	}

	fileId, err := utils.StringToObjectID(attachment.FileID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	file, err := repository.GetTaskFile(ctx.Context(), mongoDb, workspaceId, taskId, fileId)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	ctx.Set(fiber.HeaderContentType, "application/octet-stream")
	ctx.Set(fiber.HeaderContentDisposition, `attachment; filename="`+utils.SafeFileName(filepath.Base(attachment.Name))+`"`)
	ctx.Set("X-Content-Type-Options", "nosniff")
	return ctx.Send(file.Data)
}

func deleteTaskAttachmentHandler(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	taskId, attachmentId, err := taskAndAttachmentIds(ctx)
	if err != nil {
		return err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	attachment, err := queries.GetTaskAttachment(ctx.Context(), repository.GetTaskAttachmentParams{ID: attachmentId, WorkspaceID: workspaceId})
	if err != nil || attachment.TaskID != taskId {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
	}

	if fileId, err := utils.StringToObjectID(attachment.FileID); err == nil {
		if mongoDb, err := utils.GetMongoDB(); err == nil {
			_ = repository.DeleteTaskFile(ctx.Context(), mongoDb, workspaceId, fileId)
		}
	}
	if err := queries.DeleteTaskAttachment(ctx.Context(), repository.DeleteTaskAttachmentParams{
		ID:          attachmentId,
		TaskID:      taskId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "File deleted successfully")))
}

// deleteTaskAttachmentFiles removes the stored bytes when a task is deleted.
func deleteTaskAttachmentFiles(ctx *fiber.Ctx, workspaceId uuid.UUID, attachments []repository.TaskAttachment) {
	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return
	}
	for _, attachment := range attachments {
		if fileId, err := utils.StringToObjectID(attachment.FileID); err == nil {
			_ = repository.DeleteTaskFile(ctx.Context(), mongoDb, workspaceId, fileId)
		}
	}
}

func taskAndAttachmentIds(ctx *fiber.Ctx) (uuid.UUID, uuid.UUID, error) {
	taskId, err := utils.StringToUuid(ctx.Params("taskId"))
	if err != nil {
		return uuid.Nil, uuid.Nil, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown task"))
	}
	attachmentId, err := utils.StringToUuid(ctx.Params("attachmentId"))
	if err != nil {
		return uuid.Nil, uuid.Nil, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown file"))
	}
	return taskId, attachmentId, nil
}
