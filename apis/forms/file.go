package forms

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"
	"bizMate/storage"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// activeFormFromUrl resolves workspace and form from the URL and refuses forms that no longer accept responses.
func activeFormFromUrl(r *http.Request) (repository.Form, error) {
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return repository.Form{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}
	formId, err := shared.StringToUuid(r.PathValue("formId"))
	if err != nil {
		return repository.Form{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return repository.Form{}, httpx.NewError(http.StatusInternalServerError)
	}
	form, err := repository.New(pgConn).GetFormById(r.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.Form{}, httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		return repository.Form{}, httpx.NewError(http.StatusInternalServerError)
	}
	if form.Active == nil || !*form.Active {
		return repository.Form{}, httpx.NewError(http.StatusTooEarly, i18n.ToLocalStringCtx(r.Context(), "Form is not active"))
	}

	return form, nil
}

// createFormFileUploadUrl reserves an asset and presigns its S3 URL; the browser uploads directly to it.
func createFormFileUploadUrl(w http.ResponseWriter, r *http.Request) error {
	form, err := activeFormFromUrl(r)
	if err != nil {
		return err
	}

	userId, _ := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if form.AllowAnonymousResponses == nil || !*form.AllowAnonymousResponses {
		if userId == uuid.Nil {
			return httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
		}
	}
	if form.ClosesAt.Valid && time.Now().After(form.ClosesAt.Time) {
		return httpx.NewError(http.StatusGone, i18n.ToLocalStringCtx(r.Context(), "This form is closed"))
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if form.MaxResponses > 0 {
		existingResponses, err := repository.GetFormResponsesCount(r.Context(), repository.New(pgConn), repository.GetFormResponsesCountParams{
			FormID:      form.ID,
			WorkspaceID: form.WorkspaceID,
		})
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		if existingResponses >= int64(form.MaxResponses) {
			return httpx.NewError(http.StatusGone, i18n.ToLocalStringCtx(r.Context(), "This form is no longer accepting responses"))
		}
	}

	reqBody := contracts.FormFileUploadReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	if reqBody.Size > storage.MaxFileSize {
		return httpx.NewError(http.StatusRequestEntityTooLarge, i18n.ToLocalStringCtx(r.Context(), "File is too large"))
	}

	pgConn, err = dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	upload, err := storage.CreateUpload(r.Context(), repository.New(pgConn), storage.CreateParams{
		WorkspaceID: form.WorkspaceID,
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

func downloadFormFile(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	assetId, err := uuid.Parse(r.PathValue("assetId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid file id"))
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	asset, err := repository.New(pgConn).GetAsset(r.Context(), repository.GetAssetParams{ID: assetId, WorkspaceID: workspaceId})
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

// downloadFormFileThumbnail serves the preview jpg for a file answer, workspace-scoped like the full download.
func downloadFormFileThumbnail(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	assetId, err := uuid.Parse(r.PathValue("assetId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid file id"))
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	asset, err := repository.New(pgConn).GetAsset(r.Context(), repository.GetAssetParams{ID: assetId, WorkspaceID: workspaceId})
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
