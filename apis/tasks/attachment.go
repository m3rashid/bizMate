package tasks

import (
	"errors"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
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

	upload, err := utils.CreateUpload(ctx.Context(), queries, utils.CreateParams{
		WorkspaceID: workspaceId,
		CreatedByID: userId,
		Name:        reqBody.Name,
		ContentType: reqBody.ContentType,
		Size:        reqBody.Size,
	})
	if err != nil {
		if errors.Is(err, utils.ErrTooLarge) {
			return fiber.NewError(fiber.StatusRequestEntityTooLarge, i18n.ToLocalString(ctx, "File is too large"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusCreated).JSON(utils.SendResponse(contracts.AssetUpload{
		AssetID:   upload.AssetID,
		UploadURL: upload.UploadURL,
		Headers:   upload.Headers,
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

	asset, err := utils.ValidateForAttach(ctx.Context(), queries, reqBody.AssetID, workspaceId)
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
		AssetID:     asset.ID,
		CreatedByID: userId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := utils.Attach(ctx.Context(), queries, asset); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusCreated).JSON(utils.SendResponse(contracts.TaskAttachmentFromModel(attachment), i18n.ToLocalString(ctx, "File uploaded successfully")))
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

	asset, err := queries.GetAsset(ctx.Context(), repository.GetAssetParams{
		ID: attachment.AssetID, WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
	}
	url, err := utils.SignedGetURL(asset)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Redirect(url, fiber.StatusFound)
}

// downloadTaskAttachmentThumbnail serves the preview jpg: it redirects to a
// short-lived signed S3 URL, exactly like the full download.
func downloadTaskAttachmentThumbnail(ctx *fiber.Ctx) error {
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

	asset, err := queries.GetAsset(ctx.Context(), repository.GetAssetParams{ID: attachment.AssetID, WorkspaceID: workspaceId})
	if err != nil || asset.ThumbnailKey == nil || *asset.ThumbnailKey == "" {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
	}
	url, err := utils.PresignGetInlineObject(*asset.ThumbnailKey, "image/jpeg")
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Redirect(url, fiber.StatusFound)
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

	if asset, err := queries.GetAsset(ctx.Context(), repository.GetAssetParams{
		ID: attachment.AssetID, WorkspaceID: workspaceId,
	}); err == nil {
		if err := utils.Delete(ctx.Context(), queries, asset); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse[any](nil, i18n.ToLocalString(ctx, "File deleted successfully")))
}

// deleteTaskAttachmentFiles removes stored bytes when a task is deleted.
func deleteTaskAttachmentFiles(ctx *fiber.Ctx, queries *repository.Queries, workspaceId uuid.UUID, attachments []repository.TaskAttachment) {
	for _, attachment := range attachments {
		if asset, err := queries.GetAsset(ctx.Context(), repository.GetAssetParams{
			ID: attachment.AssetID, WorkspaceID: workspaceId,
		}); err == nil {
			_ = utils.Delete(ctx.Context(), queries, asset)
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
