package forms

import (
	"net/http"
	"time"

	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"
)

// run applies middleware outermost-first, mirroring utils.Route for handlers
// that are dispatched from inside another pattern.
func run(w http.ResponseWriter, r *http.Request, h utils.Handler, middleware ...func(http.Handler) http.Handler) {
	var handler http.Handler = h
	for i := len(middleware) - 1; i >= 0; i-- {
		handler = middleware[i](handler)
	}
	handler.ServeHTTP(w, r)
}

func submitRateLimitKey(r *http.Request) string {
	return "form-submit:" + r.PathValue("formId") + ":" + utils.ClientIP(r)
}

func uploadRateLimitKey(r *http.Request) string {
	return "form-upload:" + r.PathValue("workspaceId") + ":" + utils.ClientIP(r)
}

// postFormAction is the dispatcher for the POST routes that collide with
// /delete/{formId}; each action keeps its own middleware chain.
func postFormAction(w http.ResponseWriter, r *http.Request, uploadLimiter func(http.Handler) http.Handler) error {
	switch r.PathValue("action") {
	case "update-form-body":
		run(w, r, utils.Handler(updateFormBody),
			utils.CheckAuthWithWorkspace,
			permissions.CheckPermission(repository.FormObjectType, repository.PermissionLevelUpdate),
		)
	case "viewed":
		run(w, r, utils.Handler(recordFormView), utils.CheckAuthButAllowUnauthorized)
	case "upload-url":
		run(w, r, utils.Handler(createFormFileUploadUrl),
			utils.CheckAuthButAllowUnauthorized,
			uploadLimiter,
		)
	default:
		http.NotFound(w, r)
	}
	return nil
}

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	utils.Route(mux, "GET "+initialRoute+"/one/{formId}", utils.Handler(getOneForm),
		utils.CheckAuthButAllowUnauthorized,
	)

	utils.Route(mux, "POST "+initialRoute+"/create", utils.Handler(createNewForm),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormObjectType, repository.PermissionLevelCreate),
	)

	utils.Route(mux, "POST "+initialRoute+"/update", utils.Handler(updateFormById),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(mux, "GET "+initialRoute+"/all", utils.Handler(paginateForms),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormObjectType, repository.PermissionLevelRead),
	)

	utils.Route(mux, "GET "+initialRoute+"/analysis/{formId}", utils.Handler(getFormResponseAnalysis),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormAnalysisObjectType, repository.PermissionLevelRead),
	)

	utils.Route(mux, "POST "+initialRoute+"/delete/{formId}", utils.Handler(deleteFormById),
		utils.CheckAuthButAllowUnauthorized,
		permissions.CheckPermission(repository.FormObjectType, repository.PermissionLevelDelete),
	)

	utils.Route(mux, "POST "+initialRoute+"/response/{formId}/submit", utils.Handler(submitFormResponse),
		utils.CheckAuthButAllowUnauthorized,
		// one bucket per form and client: a flood from one visitor cannot lock
		// submissions for everyone, and the global limiter still caps each IP
		utils.RateLimit(60, time.Minute, submitRateLimitKey, utils.NewMemoryRateLimitStore()),
	)

	// file answers: the presigned upload URL is public like submitting a
	// response, download is workspace-scoped because only members can read
	// responses
	uploadLimiter := utils.RateLimit(20, time.Minute, uploadRateLimitKey, utils.NewMemoryRateLimitStore())

	utils.Route(mux, "GET "+initialRoute+"/file/{assetId}", utils.Handler(downloadFormFile),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelRead),
	)

	utils.Route(mux, "GET "+initialRoute+"/file/{assetId}/thumbnail", utils.Handler(downloadFormFileThumbnail),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelRead),
	)

	utils.Route(mux, "GET "+initialRoute+"/response/{formId}/count", utils.Handler(getFormResponseCount),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelRead),
	)

	// drafts and the responder's own response are registered before the
	// {responseId} routes; Go's mux prefers their literal segments too
	utils.Route(mux, "GET "+initialRoute+"/response/{formId}/draft", utils.Handler(getFormDraft),
		utils.CheckAuthButAllowUnauthorized,
	)

	utils.Route(mux, "POST "+initialRoute+"/response/{formId}/draft", utils.Handler(saveFormDraft),
		utils.CheckAuthButAllowUnauthorized,
	)

	utils.Route(mux, "POST "+initialRoute+"/response/{formId}/draft/delete", utils.Handler(deleteFormDraft),
		utils.CheckAuthButAllowUnauthorized,
	)

	utils.Route(mux, "GET "+initialRoute+"/response/{formId}/mine", utils.Handler(getMyFormResponse),
		utils.CheckAuthButAllowUnauthorized,
	)

	utils.Route(mux, "GET "+initialRoute+"/response/{formId}/all", utils.Handler(paginateFormResponses),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelRead),
	)

	utils.Route(mux, "GET "+initialRoute+"/response/{formId}/{responseId}", utils.Handler(getFormResponse),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelRead),
	)

	utils.Route(mux, "POST "+initialRoute+"/response/{formId}/{responseId}/delete", utils.Handler(deleteFormResponse),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelDelete),
	)

	utils.Route(mux, "POST "+initialRoute+"/response/{formId}/{responseId}/notes", utils.Handler(addFormResponseNote),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(mux, "POST "+initialRoute+"/response/{formId}/{responseId}/notes/{noteId}/delete", utils.Handler(deleteFormResponseNote),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(mux, "POST "+initialRoute+"/response/{formId}/{responseId}/update", utils.Handler(updateFormResponse),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(mux, "POST "+initialRoute+"/{formId}/{action}", utils.Handler(func(w http.ResponseWriter, r *http.Request) error {
		return postFormAction(w, r, uploadLimiter)
	}))
}
