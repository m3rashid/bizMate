package forms

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// activeFormFromUrl resolves the workspace from the URL and the form id from
// the path, and refuses forms that no longer accept responses.
func activeFormFromUrl(ctx *fiber.Ctx) (repository.Form, error) {
	workspaceId, err := uuid.Parse(ctx.Params("workspaceId"))
	if err != nil {
		return repository.Form{}, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}
	formId, err := utils.StringToUuid(ctx.Params("formId"))
	if err != nil {
		return repository.Form{}, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown form"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return repository.Form{}, fiber.NewError(fiber.StatusInternalServerError)
	}
	form, err := repository.New(pgConn).GetFormById(ctx.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return repository.Form{}, fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown form"))
		}
		return repository.Form{}, fiber.NewError(fiber.StatusInternalServerError)
	}
	if form.Active == nil || !*form.Active {
		return repository.Form{}, fiber.NewError(fiber.StatusTooEarly, i18n.ToLocalString(ctx, "Form is not active"))
	}

	return form, nil
}

type formFileUploadReqBody struct {
	Name        string `json:"name" validate:"required,max=255"`
	ContentType string `json:"content_type" validate:"max=150"`
	Size        int64  `json:"size" validate:"required,gt=0"`
}

// createFormFileUploadUrl reserves an asset for one answer and returns a
// presigned S3 URL. The browser uploads directly; the answer then stores the
// asset id.
func createFormFileUploadUrl(ctx *fiber.Ctx) error {
	form, err := activeFormFromUrl(ctx)
	if err != nil {
		return err
	}

	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if form.AllowAnonymousResponses == nil || !*form.AllowAnonymousResponses {
		if userId == uuid.Nil {
			return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Unauthorized"))
		}
	}
	if form.ClosesAt.Valid && time.Now().After(form.ClosesAt.Time) {
		return fiber.NewError(fiber.StatusGone, i18n.ToLocalString(ctx, "This form is closed"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if form.MaxResponses > 0 {
		existingResponses, err := repository.GetFormResponsesCount(ctx.Context(), repository.New(pgConn), repository.GetFormResponsesCountParams{
			FormID:      form.ID,
			WorkspaceID: form.WorkspaceID,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if existingResponses >= int64(form.MaxResponses) {
			return fiber.NewError(fiber.StatusGone, i18n.ToLocalString(ctx, "This form is no longer accepting responses"))
		}
	}

	reqBody := formFileUploadReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if reqBody.Size > utils.MaxFileSize {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, i18n.ToLocalString(ctx, "File is too large"))
	}

	pgConn, err = utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	upload, err := utils.CreateUpload(ctx.Context(), repository.New(pgConn), utils.CreateParams{
		WorkspaceID: form.WorkspaceID,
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

func downloadFormFile(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	assetId, err := uuid.Parse(ctx.Params("assetId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid file id"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	asset, err := repository.New(pgConn).GetAsset(ctx.Context(), repository.GetAssetParams{ID: assetId, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
	}
	url, err := utils.SignedGetURL(asset)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Redirect(url, fiber.StatusFound)
}

// downloadFormFileThumbnail serves the preview jpg for a file answer, scoped
// to the workspace like the full download.
func downloadFormFileThumbnail(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	assetId, err := uuid.Parse(ctx.Params("assetId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid file id"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	asset, err := repository.New(pgConn).GetAsset(ctx.Context(), repository.GetAssetParams{ID: assetId, WorkspaceID: workspaceId})
	if err != nil || asset.ThumbnailKey == nil || *asset.ThumbnailKey == "" {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
	}
	url, err := utils.PresignGetInlineObject(*asset.ThumbnailKey, "image/jpeg")
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Redirect(url, fiber.StatusFound)
}
