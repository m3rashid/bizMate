package forms

import (
	"net/http"
	"time"

	"bizMate/internal/api/permissions"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
)

// run applies middleware outermost-first, like httpx.Route, for handlers dispatched inside another pattern.
func run(w http.ResponseWriter, r *http.Request, h httpx.Handler, middleware ...func(http.Handler) http.Handler) {
	var handler http.Handler = h
	for i := len(middleware) - 1; i >= 0; i-- {
		handler = middleware[i](handler)
	}
	handler.ServeHTTP(w, r)
}

func submitRateLimitKey(r *http.Request) string {
	return "form-submit:" + r.PathValue("formId") + ":" + httpx.ClientIP(r)
}

func uploadRateLimitKey(r *http.Request) string {
	return "form-upload:" + r.PathValue("workspaceId") + ":" + httpx.ClientIP(r)
}

// postFormAction dispatches POST routes that collide with /delete/{formId}; each action keeps its middleware chain.
func postFormAction(w http.ResponseWriter, r *http.Request, uploadLimiter func(http.Handler) http.Handler) error {
	switch r.PathValue("action") {
	case "update-form-body":
		run(w, r, httpx.Handler(updateFormBody),
			authn.CheckAuthWithWorkspace,
			permissions.CheckPermission(repository.FormObjectType, repository.PermissionLevelUpdate),
		)
	case "viewed":
		run(w, r, httpx.Handler(recordFormView), authn.CheckAuthButAllowUnauthorized)
	case "upload-url":
		run(w, r, httpx.Handler(createFormFileUploadUrl),
			authn.CheckAuthButAllowUnauthorized,
			uploadLimiter,
		)
	default:
		http.NotFound(w, r)
	}
	return nil
}

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	httpx.Route(mux, "GET "+initialRoute+"/one/{formId}", httpx.Handler(getOneForm),
		authn.CheckAuthButAllowUnauthorized,
	)

	httpx.Route(mux, "POST "+initialRoute+"/create", httpx.Handler(createNewForm),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(mux, "POST "+initialRoute+"/update", httpx.Handler(updateFormById),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(mux, "GET "+initialRoute+"/all", httpx.Handler(paginateForms),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET "+initialRoute+"/analysis/{formId}", httpx.Handler(getFormResponseAnalysis),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormAnalysisObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "POST "+initialRoute+"/delete/{formId}", httpx.Handler(deleteFormById),
		authn.CheckAuthButAllowUnauthorized,
		permissions.CheckPermission(repository.FormObjectType, repository.PermissionLevelDelete),
	)

	httpx.Route(mux, "POST "+initialRoute+"/response/{formId}/submit", httpx.Handler(submitFormResponse),
		authn.CheckAuthButAllowUnauthorized,
		// one bucket per form and client: one visitor's flood cannot lock everyone out; the global limiter still caps each IP
		httpx.RateLimit(60, time.Minute, submitRateLimitKey, httpx.NewMemoryRateLimitStore()),
	)

	// file answers: presigned upload is public like submitting, download is workspace-scoped since only members read responses
	uploadLimiter := httpx.RateLimit(20, time.Minute, uploadRateLimitKey, httpx.NewMemoryRateLimitStore())

	httpx.Route(mux, "GET "+initialRoute+"/file/{assetId}", httpx.Handler(downloadFormFile),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET "+initialRoute+"/file/{assetId}/thumbnail", httpx.Handler(downloadFormFileThumbnail),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET "+initialRoute+"/response/{formId}/count", httpx.Handler(getFormResponseCount),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelRead),
	)

	// drafts and the responder's own response register before the {responseId} routes; Go's mux prefers literal segments too
	httpx.Route(mux, "GET "+initialRoute+"/response/{formId}/draft", httpx.Handler(getFormDraft),
		authn.CheckAuthButAllowUnauthorized,
	)

	httpx.Route(mux, "POST "+initialRoute+"/response/{formId}/draft", httpx.Handler(saveFormDraft),
		authn.CheckAuthButAllowUnauthorized,
	)

	httpx.Route(mux, "POST "+initialRoute+"/response/{formId}/draft/delete", httpx.Handler(deleteFormDraft),
		authn.CheckAuthButAllowUnauthorized,
	)

	httpx.Route(mux, "GET "+initialRoute+"/response/{formId}/mine", httpx.Handler(getMyFormResponse),
		authn.CheckAuthButAllowUnauthorized,
	)

	httpx.Route(mux, "GET "+initialRoute+"/response/{formId}/all", httpx.Handler(paginateFormResponses),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET "+initialRoute+"/response/{formId}/{responseId}", httpx.Handler(getFormResponse),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "POST "+initialRoute+"/response/{formId}/{responseId}/delete", httpx.Handler(deleteFormResponse),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelDelete),
	)

	httpx.Route(mux, "POST "+initialRoute+"/response/{formId}/{responseId}/notes", httpx.Handler(addFormResponseNote),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(mux, "POST "+initialRoute+"/response/{formId}/{responseId}/notes/{noteId}/delete", httpx.Handler(deleteFormResponseNote),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(mux, "POST "+initialRoute+"/response/{formId}/{responseId}/update", httpx.Handler(updateFormResponse),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.FormResponsesObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(mux, "POST "+initialRoute+"/{formId}/{action}", httpx.Handler(func(w http.ResponseWriter, r *http.Request) error {
		return postFormAction(w, r, uploadLimiter)
	}))
}
