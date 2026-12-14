package forms

import (
	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/limiter"
)

func Setup(initialRoute string, app *fiber.App) {
	app.Get(initialRoute+"/one/:formId", utils.CheckAuthMiddlewareButAllowUnauthorized, getOneForm)

	app.Post(
		initialRoute+"/create",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormObjectType, repository.PermissionLevelCreate),
		createNewForm,
	)

	app.Post(
		initialRoute+"/:formId/update-form-body",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormObjectType, repository.PermissionLevelUpdate),
		updateFormBody,
	)

	app.Post(
		initialRoute+"/update",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormObjectType, repository.PermissionLevelUpdate),
		updateFormById,
	)

	app.Get(
		initialRoute+"/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormObjectType, repository.PermissionLevelRead),
		paginateForms,
	)

	app.Get(
		initialRoute+"/analysis/:formId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormAnalysisObjectType, repository.PermissionLevelRead),
		getFormResponseAnalysis,
	)

	app.Post(
		initialRoute+"/delete/:formId",
		utils.CheckAuthMiddlewareButAllowUnauthorized,
		permissions.CheckPermissionMiddleware(repository.FormObjectType, repository.PermissionLevelDelete),
		deleteFormById,
	)

	app.Post(
		initialRoute+"/response/:formId/submit",
		utils.CheckAuthMiddlewareButAllowUnauthorized,
		// one bucket per form and client: a flood from one visitor cannot lock
		// submissions for everyone, and the global limiter still caps each IP
		limiter.New(limiter.Config{
			Max:        60,
			Expiration: time.Minute,
			KeyGenerator: func(ctx *fiber.Ctx) string {
				return "form-submit:" + ctx.Params("formId") + ":" + ctx.IP()
			},
		}),
		submitFormResponse,
	)

	app.Post(
		initialRoute+"/:formId/viewed",
		utils.CheckAuthMiddlewareButAllowUnauthorized,
		recordFormView,
	)

	// file answers: the presigned upload URL is public like submitting a
	// response, download is workspace-scoped because only members can read
	// responses
	app.Post(
		initialRoute+"/:formId/upload-url",
		utils.CheckAuthMiddlewareButAllowUnauthorized,
		limiter.New(limiter.Config{
			Max:        20,
			Expiration: time.Minute,
			KeyGenerator: func(ctx *fiber.Ctx) string {
				return "form-upload:" + ctx.Params("workspaceId") + ":" + ctx.IP()
			},
		}),
		createFormFileUploadUrl,
	)

	app.Get(
		initialRoute+"/file/:assetId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormResponsesObjectType, repository.PermissionLevelRead),
		downloadFormFile,
	)

	app.Get(
		initialRoute+"/file/:assetId/thumbnail",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormResponsesObjectType, repository.PermissionLevelRead),
		downloadFormFileThumbnail,
	)

	app.Get(
		initialRoute+"/response/:formId/count",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormResponsesObjectType, repository.PermissionLevelRead),
		getFormResponseCount,
	)

	// drafts and the responder's own response are registered before the
	// :responseId routes so their literal segments win
	app.Get(
		initialRoute+"/response/:formId/draft",
		utils.CheckAuthMiddlewareButAllowUnauthorized,
		getFormDraft,
	)

	app.Post(
		initialRoute+"/response/:formId/draft",
		utils.CheckAuthMiddlewareButAllowUnauthorized,
		saveFormDraft,
	)

	app.Post(
		initialRoute+"/response/:formId/draft/delete",
		utils.CheckAuthMiddlewareButAllowUnauthorized,
		deleteFormDraft,
	)

	app.Get(
		initialRoute+"/response/:formId/mine",
		utils.CheckAuthMiddlewareButAllowUnauthorized,
		getMyFormResponse,
	)

	app.Get(
		initialRoute+"/response/:formId/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormResponsesObjectType, repository.PermissionLevelRead),
		paginateFormResponses,
	)

	// registered after /count and /all so those literal segments win over :responseId
	app.Get(
		initialRoute+"/response/:formId/:responseId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormResponsesObjectType, repository.PermissionLevelRead),
		getFormResponse,
	)

	app.Post(
		initialRoute+"/response/:formId/:responseId/delete",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormResponsesObjectType, repository.PermissionLevelDelete),
		deleteFormResponse,
	)

	app.Post(
		initialRoute+"/response/:formId/:responseId/notes",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormResponsesObjectType, repository.PermissionLevelUpdate),
		addFormResponseNote,
	)

	app.Post(
		initialRoute+"/response/:formId/:responseId/notes/:noteId/delete",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormResponsesObjectType, repository.PermissionLevelUpdate),
		deleteFormResponseNote,
	)

	app.Post(
		initialRoute+"/response/:formId/:responseId/update",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormResponsesObjectType, repository.PermissionLevelUpdate),
		updateFormResponse,
	)
}
