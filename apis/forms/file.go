package forms

import (
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/bson/primitive"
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
func activeFormFromRequest(ctx *fiber.Ctx) (repository.Form, error) {
	workspaceId, err := uuid.Parse(ctx.Params("workspaceId"))
	if err != nil {
		return repository.Form{}, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
	}

	formId, err := utils.StringToUuid(ctx.FormValue("form_id"))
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

func uploadFormFile(ctx *fiber.Ctx) error {
	form, err := activeFormFromRequest(ctx)
	if err != nil {
		return err
	}
	scope := repository.GetAllFormResponsesParams{FormID: form.ID, WorkspaceID: form.WorkspaceID}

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
	fileCount, err := repository.CountFormFilesByFormId(ctx.Context(), mongoDb, scope)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if fileCount >= maxFormFilesPerForm {
		// reclaim uploads no response references (junk an attacker posted):
		// otherwise 200 throwaway uploads would block real file answers forever
		if err := purgeOrphanFormFiles(ctx, mongoDb, form, scope); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		fileCount, err = repository.CountFormFilesByFormId(ctx.Context(), mongoDb, scope)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		if fileCount >= maxFormFilesPerForm {
			return fiber.NewError(fiber.StatusTooManyRequests, i18n.ToLocalString(ctx, "This form has reached its upload limit"))
		}
	}

	fileId, err := repository.CreateFormFile(ctx.Context(), mongoDb, repository.CreateFormFileParams{
		WorkspaceID: form.WorkspaceID,
		FormID:      form.ID,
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

// purgeOrphanFormFiles deletes uploads no live response references, so junk
// uploads cannot permanently consume the per-form quota.
func purgeOrphanFormFiles(ctx *fiber.Ctx, mongoDb *mongo.Database, form repository.Form, scope repository.GetAllFormResponsesParams) error {
	referenced := map[primitive.ObjectID]bool{}
	if err := repository.ForEachFormResponse(ctx.Context(), mongoDb, scope, func(response repository.FormResponse) error {
		for _, id := range responseFileIds(form.FormBody, response.Response) {
			referenced[id] = true
		}
		return nil
	}); err != nil {
		return err
	}
	return repository.DeleteUnreferencedFormFiles(ctx.Context(), mongoDb, scope, referenced, time.Now().Add(-time.Hour))
}
