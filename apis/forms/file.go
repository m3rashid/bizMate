package forms

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// activeFormFromUrl resolves the workspace from the URL and the form id from
// the path, and refuses forms that no longer accept responses.
func activeFormFromUrl(r *http.Request) (repository.Form, error) {
	workspaceId, err := uuid.Parse(r.PathValue("workspaceId"))
	if err != nil {
		return repository.Form{}, utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}
	formId, err := utils.StringToUuid(r.PathValue("formId"))
	if err != nil {
		return repository.Form{}, utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.Form{}, utils.NewError(http.StatusInternalServerError)
	}
	form, err := repository.New(pgConn).GetFormById(r.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.Form{}, utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		return repository.Form{}, utils.NewError(http.StatusInternalServerError)
	}
	if form.Active == nil || !*form.Active {
		return repository.Form{}, utils.NewError(http.StatusTooEarly, i18n.ToLocalStringCtx(r.Context(), "Form is not active"))
	}

	return form, nil
}

// createFormFileUploadUrl reserves an asset for one answer and returns a
// presigned S3 URL. The browser uploads directly; the answer then stores the
// asset id.
func createFormFileUploadUrl(w http.ResponseWriter, r *http.Request) error {
	form, err := activeFormFromUrl(r)
	if err != nil {
		return err
	}

	userId, _ := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if form.AllowAnonymousResponses == nil || !*form.AllowAnonymousResponses {
		if userId == uuid.Nil {
			return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
		}
	}
	if form.ClosesAt.Valid && time.Now().After(form.ClosesAt.Time) {
		return utils.NewError(http.StatusGone, i18n.ToLocalStringCtx(r.Context(), "This form is closed"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if form.MaxResponses > 0 {
		existingResponses, err := repository.GetFormResponsesCount(r.Context(), repository.New(pgConn), repository.GetFormResponsesCountParams{
			FormID:      form.ID,
			WorkspaceID: form.WorkspaceID,
		})
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		if existingResponses >= int64(form.MaxResponses) {
			return utils.NewError(http.StatusGone, i18n.ToLocalStringCtx(r.Context(), "This form is no longer accepting responses"))
		}
	}

	reqBody := contracts.FormFileUploadReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	if reqBody.Size > utils.MaxFileSize {
		return utils.NewError(http.StatusRequestEntityTooLarge, i18n.ToLocalStringCtx(r.Context(), "File is too large"))
	}

	pgConn, err = utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	upload, err := utils.CreateUpload(r.Context(), repository.New(pgConn), utils.CreateParams{
		WorkspaceID: form.WorkspaceID,
		CreatedByID: userId,
		Name:        reqBody.Name,
		ContentType: reqBody.ContentType,
		Size:        reqBody.Size,
	})
	if err != nil {
		if errors.Is(err, utils.ErrTooLarge) {
			return utils.NewError(http.StatusRequestEntityTooLarge, i18n.ToLocalStringCtx(r.Context(), "File is too large"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusCreated, utils.SendResponse(contracts.AssetUpload{
		AssetID:   upload.AssetID,
		UploadURL: upload.UploadURL,
		Headers:   upload.Headers,
	}, i18n.ToLocalStringCtx(r.Context(), "Upload URL created successfully")))
	return nil
}

func downloadFormFile(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	assetId, err := uuid.Parse(r.PathValue("assetId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid file id"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	asset, err := repository.New(pgConn).GetAsset(r.Context(), repository.GetAssetParams{ID: assetId, WorkspaceID: workspaceId})
	if err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
	}
	url, err := utils.SignedGetURL(asset)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	http.Redirect(w, r, url, http.StatusFound)
	return nil
}

// downloadFormFileThumbnail serves the preview jpg for a file answer, scoped
// to the workspace like the full download.
func downloadFormFileThumbnail(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown workspace"))
	}

	assetId, err := uuid.Parse(r.PathValue("assetId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid file id"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	asset, err := repository.New(pgConn).GetAsset(r.Context(), repository.GetAssetParams{ID: assetId, WorkspaceID: workspaceId})
	if err != nil || asset.ThumbnailKey == nil || *asset.ThumbnailKey == "" {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown file"))
	}
	url, err := utils.PresignGetInlineObject(*asset.ThumbnailKey, "image/jpeg")
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	http.Redirect(w, r, url, http.StatusFound)
	return nil
}
