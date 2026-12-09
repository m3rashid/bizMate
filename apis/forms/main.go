package forms

import (
	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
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
		submitFormResponse,
	)

	app.Post(
		initialRoute+"/:formId/viewed",
		utils.CheckAuthMiddlewareButAllowUnauthorized,
		recordFormView,
	)

	// file answers: upload is public like submitting a response, download is
	// workspace-scoped because only members can read responses
	app.Post(
		initialRoute+"/upload",
		utils.CheckAuthMiddlewareButAllowUnauthorized,
		uploadFormFile,
	)

	app.Get(
		initialRoute+"/file/:fileId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormResponsesObjectType, repository.PermissionLevelRead),
		downloadFormFile,
	)

	app.Get(
		initialRoute+"/response/:formId/count",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.FormResponsesObjectType, repository.PermissionLevelRead),
		getFormResponseCount,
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
