package forms

import (
	"bizMate/assets"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/mongo"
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
	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if form.MaxResponses > 0 {
		existingResponses, err := repository.GetFormResponsesCount(ctx.Context(), mongoDb, repository.GetFormResponsesCountParams{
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
	if reqBody.Size > assets.MaxFileSize {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, i18n.ToLocalString(ctx, "File is too large"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	upload, err := assets.CreateUpload(ctx.Context(), repository.New(pgConn), assets.CreateParams{
		WorkspaceID: form.WorkspaceID,
		CreatedByID: userId,
		FormID:      form.ID,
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

func downloadFormFile(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	rawId := ctx.Params("fileId")
	if assetId, err := uuid.Parse(rawId); err == nil {
		pgConn, err := utils.GetPostgresDB()
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		asset, err := repository.New(pgConn).GetAsset(ctx.Context(), repository.GetAssetParams{ID: assetId, WorkspaceID: workspaceId})
		if err != nil {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
		}
		url, err := assets.SignedGetURL(asset)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		return ctx.Redirect(url, fiber.StatusFound)
	}

	// legacy answers store a Mongo ObjectID: serve their bytes until a
	// backfill moves them to S3
	fileId, err := utils.StringToObjectID(rawId)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid file id"))
	}
	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	file, err := repository.GetFormFile(ctx.Context(), mongoDb, workspaceId, fileId)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown file"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	ctx.Set(fiber.HeaderContentType, "application/octet-stream")
	ctx.Set(fiber.HeaderContentDisposition, `attachment; filename="`+safeFileName(file.Name)+`"`)
	// never let a browser sniff the uploaded bytes into HTML
	ctx.Set("X-Content-Type-Options", "nosniff")
	return ctx.Send(file.Data)
}

func safeFileName(name string) string {
	return utils.SafeFileName(name)
}
