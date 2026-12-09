package forms

import (
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"errors"
	"io"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/mongo"
)

// maxFormFileSize bounds one anonymous upload; the whole file is read into a
// single Mongo document, which must stay well below the 16MB BSON limit. It
// matches Fiber's default 4MB request body limit, which the app does not raise.
const maxFormFileSize = 4 * 1024 * 1024

// maxFormFilesPerForm bounds retained uploads; deleting the form purges them.
const maxFormFilesPerForm = 200

// activeFormFromRequest resolves the workspace from the URL and the form id
// from the multipart body, and refuses forms that no longer accept responses.
func activeFormFromRequest(ctx *fiber.Ctx) (uuid.UUID, uuid.UUID, error) {
	workspaceId, err := uuid.Parse(ctx.Params("workspaceId"))
	if err != nil {
		return uuid.Nil, uuid.Nil, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	formId, err := utils.StringToUuid(ctx.FormValue("form_id"))
	if err != nil {
		return uuid.Nil, uuid.Nil, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown form"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return uuid.Nil, uuid.Nil, fiber.NewError(fiber.StatusInternalServerError)
	}
	form, err := repository.New(pgConn).GetFormById(ctx.Context(), repository.GetFormByIdParams{ID: formId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, uuid.Nil, fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown form"))
		}
		return uuid.Nil, uuid.Nil, fiber.NewError(fiber.StatusInternalServerError)
	}
	if form.Active == nil || !*form.Active {
		return uuid.Nil, uuid.Nil, fiber.NewError(fiber.StatusTooEarly, i18n.ToLocalString(ctx, "Form is not active"))
	}

	return workspaceId, form.ID, nil
}

func uploadFormFile(ctx *fiber.Ctx) error {
	workspaceId, formId, err := activeFormFromRequest(ctx)
	if err != nil {
		return err
	}

	file, err := ctx.FormFile("file")
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "File is required"))
	}
	if file.Size <= 0 || file.Size > maxFormFileSize {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, i18n.ToLocalString(ctx, "File is too large"))
	}

	reader, err := file.Open()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer reader.Close()

	data, err := io.ReadAll(io.LimitReader(reader, maxFormFileSize+1))
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if len(data) > maxFormFileSize {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, i18n.ToLocalString(ctx, "File is too large"))
	}

	contentType := file.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// uploaded files are retained until their form is deleted: cap how many one
	// form can accumulate so anonymous uploads cannot grow storage without bound
	fileCount, err := repository.CountFormFilesByFormId(ctx.Context(), mongoDb, repository.GetAllFormResponsesParams{
		FormID: formId, WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if fileCount >= maxFormFilesPerForm {
		return fiber.NewError(fiber.StatusTooManyRequests, i18n.ToLocalString(ctx, "This form has reached its upload limit"))
	}

	fileId, err := repository.CreateFormFile(ctx.Context(), mongoDb, repository.CreateFormFileParams{
		WorkspaceID: workspaceId,
		FormID:      formId,
		Name:        safeFileName(file.Filename),
		ContentType: contentType,
		Size:        int64(len(data)),
		Data:        data,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusCreated).JSON(
		utils.SendResponse(fileId.Hex(), i18n.ToLocalString(ctx, "File uploaded successfully")),
	)
}

func downloadFormFile(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	fileId, err := utils.StringToObjectID(ctx.Params("fileId"))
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

// safeFileName keeps a stored name from splitting response headers: CR, LF,
// quotes, backslashes and control characters are dropped.
func safeFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < 32 || r == 127 {
			return -1
		}
		return r
	}, filepath.Base(name))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	return name
}
