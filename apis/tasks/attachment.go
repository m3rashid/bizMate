package tasks

import (
	"errors"
	"path/filepath"

	"bizMate/assets"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"go.mongodb.org/mongo-driver/mongo"
)

type createTaskAttachmentUploadReqBody struct {
	Name        string `json:"name" validate:"required,max=255"`
	ContentType string `json:"content_type" validate:"max=150"`
	Size        int64  `json:"size" validate:"required,gt=0"`
}

// createTaskAttachmentUploadUrl reserves an asset and returns a presigned S3
// URL; the browser uploads the bytes directly and then attaches the asset id.
func createTaskAttachmentUploadUrl(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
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
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown task"))
	}

	reqBody := createTaskAttachmentUploadReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	upload, err := assets.CreateUpload(ctx.Context(), queries, assets.CreateParams{
		WorkspaceID: workspaceId,
		CreatedByID: userId,
		Name:        reqBody.Name,
		ContentType: reqBody.ContentType,
		Size:        reqBody.Size,
	})
	if err != nil {
		if errors.Is(err, assets.ErrTooLarge) {
			return fiber.NewError(fiber.StatusRequestEntityTooLarge, i18n.ToLocalString(ctx, "File is too large"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusCreated).JSON(utils.SendResponse(fiber.Map{
		"asset_id":   upload.AssetID,
		"upload_url": upload.UploadURL,
		"headers":    upload.Headers,
	}, i18n.ToLocalString(ctx, "Upload URL created successfully")))
}

type createTaskAttachmentReqBody struct {
	AssetID uuid.UUID `json:"asset_id" validate:"required"`
}

func uploadTaskAttachment(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	taskId, err := utils.StringToUuid(ctx.Params("taskId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown task"))
	}

	reqBody := createTaskAttachmentReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetTaskById(ctx.Context(), repository.GetTaskByIdParams{ID: taskId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown task"))
	}

	asset, err := assets.ValidateForAttach(ctx.Context(), queries, reqBody.AssetID, workspaceId, nil)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown file"))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	attachment, err := queries.CreateTaskAttachment(ctx.Context(), repository.CreateTaskAttachmentParams{
		ID:          id,
		TaskID:      taskId,
		WorkspaceID: workspaceId,
		Name:        asset.Name,
		ContentType: asset.ContentType,
		Size:        asset.Size,
		AssetID:     pgtype.UUID{Bytes: asset.ID, Valid: true},
		CreatedByID: userId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := assets.Attach(ctx.Context(), queries, asset); err != nil {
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
	queries := repository.New(pgConn)
	attachment, err := queries.GetTaskAttachment(ctx.Context(), repository.GetTaskAttachmentParams{ID: attachmentId, WorkspaceID: workspaceId})
	if err != nil || attachment.TaskID != taskId {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
	}

	if attachment.AssetID.Valid {
		asset, err := queries.GetAsset(ctx.Context(), repository.GetAssetParams{
			ID: uuid.UUID(attachment.AssetID.Bytes), WorkspaceID: workspaceId,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
		}
		url, err := assets.SignedGetURL(asset)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		return ctx.Redirect(url, fiber.StatusFound)
	}

	// legacy rows: bytes still live in Mongo until a backfill moves them
	if attachment.FileID == nil || *attachment.FileID == "" {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
	}
	fileId, err := utils.StringToObjectID(*attachment.FileID)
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

	if err := queries.DeleteTaskAttachment(ctx.Context(), repository.DeleteTaskAttachmentParams{
		ID: attachmentId, TaskID: taskId, WorkspaceID: workspaceId,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if attachment.AssetID.Valid {
		if asset, err := queries.GetAsset(ctx.Context(), repository.GetAssetParams{
			ID: uuid.UUID(attachment.AssetID.Bytes), WorkspaceID: workspaceId,
		}); err == nil {
			if err := assets.Delete(ctx.Context(), queries, asset); err != nil {
				return fiber.NewError(fiber.StatusInternalServerError)
			}
		}
	} else if attachment.FileID != nil && *attachment.FileID != "" {
		if fileId, err := utils.StringToObjectID(*attachment.FileID); err == nil {
			if mongoDb, err := utils.GetMongoDB(); err == nil {
				_ = repository.DeleteTaskFile(ctx.Context(), mongoDb, workspaceId, fileId)
			}
		}
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "File deleted successfully")))
}

// deleteTaskAttachmentFiles removes stored bytes when a task is deleted.
func deleteTaskAttachmentFiles(ctx *fiber.Ctx, queries *repository.Queries, workspaceId uuid.UUID, attachments []repository.TaskAttachment) {
	for _, attachment := range attachments {
		if attachment.AssetID.Valid {
			if asset, err := queries.GetAsset(ctx.Context(), repository.GetAssetParams{
				ID: uuid.UUID(attachment.AssetID.Bytes), WorkspaceID: workspaceId,
			}); err == nil {
				_ = assets.Delete(ctx.Context(), queries, asset)
			}
			continue
		}
		if attachment.FileID == nil || *attachment.FileID == "" {
			continue
		}
		if fileId, err := utils.StringToObjectID(*attachment.FileID); err == nil {
			if mongoDb, err := utils.GetMongoDB(); err == nil {
				_ = repository.DeleteTaskFile(ctx.Context(), mongoDb, workspaceId, fileId)
			}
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
