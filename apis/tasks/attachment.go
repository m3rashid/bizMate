package tasks

import (
	"context"
	"errors"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"
	"bizMate/storage"

	"github.com/google/uuid"
)

// createTaskAttachmentUploadUrl reserves an asset and presigns its S3 URL; browser uploads it, then attaches the id.
func createTaskAttachmentUploadUrl(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetTaskById(r.Context(), repository.GetTaskByIdParams{ID: taskId, WorkspaceID: workspaceId}); err != nil {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	reqBody := contracts.CreateTaskAttachmentUploadReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	upload, err := storage.CreateUpload(r.Context(), queries, storage.CreateParams{
		WorkspaceID: workspaceId,
		CreatedByID: userId,
		Name:        reqBody.Name,
		ContentType: reqBody.ContentType,
		Size:        reqBody.Size,
	})
	if err != nil {
		if errors.Is(err, storage.ErrTooLarge) {
			return httpx.NewError(http.StatusRequestEntityTooLarge, i18n.ToLocalStringCtx(r.Context(), "File is too large"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusCreated, httpx.SendResponse(contracts.AssetUpload{
		AssetID:   upload.AssetID,
		UploadURL: upload.UploadURL,
		Headers:   upload.Headers,
	}, i18n.ToLocalStringCtx(r.Context(), "Upload URL created successfully")))
	return nil
}

func uploadTaskAttachment(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	reqBody := contracts.CreateTaskAttachmentReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetTaskById(r.Context(), repository.GetTaskByIdParams{ID: taskId, WorkspaceID: workspaceId}); err != nil {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}

	asset, err := storage.ValidateForAttach(r.Context(), queries, reqBody.AssetID, workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	attachment, err := queries.CreateTaskAttachment(r.Context(), repository.CreateTaskAttachmentParams{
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
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := storage.Attach(r.Context(), queries, asset); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusCreated, httpx.SendResponse(contracts.TaskAttachmentFromModel(attachment), i18n.ToLocalStringCtx(r.Context(), "File uploaded successfully")))
	return nil
}

func downloadTaskAttachment(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, attachmentId, err := taskAndAttachmentIds(r)
	if err != nil {
		return err
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	attachment, err := queries.GetTaskAttachment(r.Context(), repository.GetTaskAttachmentParams{ID: attachmentId, WorkspaceID: workspaceId})
	if err != nil || attachment.TaskID != taskId {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
	}

	asset, err := queries.GetAsset(r.Context(), repository.GetAssetParams{
		ID: attachment.AssetID, WorkspaceID: workspaceId,
	})
	if err != nil {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
	}
	url, err := storage.SignedGetURL(asset)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	http.Redirect(w, r, url, http.StatusFound)
	return nil
}

// downloadTaskAttachmentThumbnail serves the preview jpg via a short-lived signed S3 redirect, like the full download.
func downloadTaskAttachmentThumbnail(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, attachmentId, err := taskAndAttachmentIds(r)
	if err != nil {
		return err
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	attachment, err := queries.GetTaskAttachment(r.Context(), repository.GetTaskAttachmentParams{ID: attachmentId, WorkspaceID: workspaceId})
	if err != nil || attachment.TaskID != taskId {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
	}

	asset, err := queries.GetAsset(r.Context(), repository.GetAssetParams{ID: attachment.AssetID, WorkspaceID: workspaceId})
	if err != nil || asset.ThumbnailKey == nil || *asset.ThumbnailKey == "" {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
	}
	url, err := storage.PresignGetInlineObject(*asset.ThumbnailKey, "image/jpeg")
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	http.Redirect(w, r, url, http.StatusFound)
	return nil
}

func deleteTaskAttachmentHandler(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	taskId, attachmentId, err := taskAndAttachmentIds(r)
	if err != nil {
		return err
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	attachment, err := queries.GetTaskAttachment(r.Context(), repository.GetTaskAttachmentParams{ID: attachmentId, WorkspaceID: workspaceId})
	if err != nil || attachment.TaskID != taskId {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
	}

	if err := queries.DeleteTaskAttachment(r.Context(), repository.DeleteTaskAttachmentParams{
		ID: attachmentId, TaskID: taskId, WorkspaceID: workspaceId,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	if asset, err := queries.GetAsset(r.Context(), repository.GetAssetParams{
		ID: attachment.AssetID, WorkspaceID: workspaceId,
	}); err == nil {
		if err := storage.Delete(r.Context(), queries, asset); err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "File deleted successfully")))
	return nil
}

func deleteTaskAttachmentFiles(ctx context.Context, queries *repository.Queries, workspaceId uuid.UUID, attachments []repository.TaskAttachment) {
	for _, attachment := range attachments {
		if asset, err := queries.GetAsset(ctx, repository.GetAssetParams{
			ID: attachment.AssetID, WorkspaceID: workspaceId,
		}); err == nil {
			_ = storage.Delete(ctx, queries, asset)
		}
	}
}

func taskAndAttachmentIds(r *http.Request) (uuid.UUID, uuid.UUID, error) {
	taskId, err := shared.StringToUuid(r.PathValue("taskId"))
	if err != nil {
		return uuid.Nil, uuid.Nil, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown task"))
	}
	attachmentId, err := shared.StringToUuid(r.PathValue("attachmentId"))
	if err != nil {
		return uuid.Nil, uuid.Nil, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
	}
	return taskId, attachmentId, nil
}
