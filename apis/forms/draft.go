package forms

import (
	"bizMate/assets"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"
	"encoding/json"
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

// maxDraftSize caps one saved draft: a partial answer set is small, and the
// endpoint is anonymous.
const maxDraftSize = 100 * 1024

// draftKey identifies whose draft this is: a member's account, or the random
// token an anonymous responder keeps in their browser.
func draftKey(ctx *fiber.Ctx, token string) string {
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId != uuid.Nil {
		return "user:" + userId.String()
	}
	if len(token) >= 8 && len(token) <= 100 {
		return "token:" + token
	}
	return ""
}

// formFromUrl resolves the workspace from the URL and the form id from the
// path, the same tenant scoping the public submit route uses.
func formFromUrl(ctx *fiber.Ctx) (repository.Form, error) {
	formId, err := utils.StringToUuid(ctx.Params("formId"))
	if err != nil {
		return repository.Form{}, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid form id"))
	}
	workspaceId, err := uuid.Parse(ctx.Params("workspaceId"))
	if err != nil {
		return repository.Form{}, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown workspace"))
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
	return form, nil
}

type saveDraftReqBody struct {
	Token    string                 `json:"token"`
	Response map[string]interface{} `json:"response"`
}

func saveFormDraft(ctx *fiber.Ctx) error {
	form, err := formFromUrl(ctx)
	if err != nil {
		return err
	}

	reqBody := saveDraftReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	key := draftKey(ctx, reqBody.Token)
	if key == "" {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid draft token"))
	}
	if reqBody.Response == nil {
		reqBody.Response = map[string]interface{}{}
	}
	encoded, err := json.Marshal(reqBody.Response)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid draft"))
	}
	if len(encoded) > maxDraftSize {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, i18n.ToLocalString(ctx, "Draft is too large"))
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := repository.UpsertFormDraft(ctx.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	}, reqBody.Response); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// keep files the draft still needs past the short unattached window
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if assetIds := responseAssetIds(form.FormBody, reqBody.Response); len(assetIds) > 0 {
		if err := assets.ExtendForDraft(ctx.Context(), repository.New(pgConn), assetIds, form.WorkspaceID, form.ID); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	}
	// legacy drafts still reference Mongo file ids
	if fileIds := responseFileIds(form.FormBody, reqBody.Response); len(fileIds) > 0 {
		if err := repository.ExtendFormFilesExpiry(ctx.Context(), mongoDb, form.WorkspaceID, fileIds, time.Now().Add(repository.FormFileDraftTTL)); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "Draft saved successfully")),
	)
}

func getFormDraft(ctx *fiber.Ctx) error {
	form, err := formFromUrl(ctx)
	if err != nil {
		return err
	}
	key := draftKey(ctx, ctx.Query("token"))
	if key == "" {
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Draft fetched successfully")))
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	draft, err := repository.GetFormDraft(ctx.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	})
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Draft fetched successfully")))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(draft.Response, i18n.ToLocalString(ctx, "Draft fetched successfully")))
}

func deleteFormDraft(ctx *fiber.Ctx) error {
	form, err := formFromUrl(ctx)
	if err != nil {
		return err
	}
	key := draftKey(ctx, ctx.Query("token"))
	if key == "" {
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Draft deleted successfully")))
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := repository.DeleteFormDraft(ctx.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Draft deleted successfully")))
}

// getMyFormResponse returns the signed-in responder's earlier answer, so a form
// that allows edits can reopen it prefilled.
func getMyFormResponse(ctx *fiber.Ctx) error {
	form, err := formFromUrl(ctx)
	if err != nil {
		return err
	}
	userId, _ := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil {
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Response fetched successfully")))
	}

	empty := func() error {
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Response fetched successfully")))
	}
	if !form.AllowResponseUpdate {
		return empty()
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	response, err := repository.FindLatestUserFormResponse(ctx.Context(), mongoDb, repository.GetAllFormResponsesParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID,
	}, userId)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return empty()
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// only the answers: notes, status and assignee are member-only review data
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(myFormResponse{
		ID:        response.ID,
		Response:  response.Response,
		CreatedAt: response.CreatedAt,
	}, i18n.ToLocalString(ctx, "Response fetched successfully")))
}

type myFormResponse struct {
	ID        primitive.ObjectID     `json:"id"`
	Response  map[string]interface{} `json:"response"`
	CreatedAt time.Time              `json:"created_at"`
}

// clearDraft removes a draft once its answers were submitted; failures are
// harmless because the draft expires.
func clearDraft(ctx *fiber.Ctx, form repository.Form, token string) {
	key := draftKey(ctx, token)
	if key == "" {
		return
	}
	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return
	}
	_ = repository.DeleteFormDraft(ctx.Context(), mongoDb, repository.FormDraftParams{
		FormID: form.ID, WorkspaceID: form.WorkspaceID, DraftKey: key,
	})
}
