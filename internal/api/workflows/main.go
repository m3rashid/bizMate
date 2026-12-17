package workflows

import (
	"net/http"

	"bizMate/internal/api/permissions"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	httpx.Route(
		mux,
		"GET "+initialRoute+"/all",
		httpx.Handler(listWorkflows),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/meta",
		httpx.Handler(getWorkflowMeta),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	// ServeMux rejects overlapping wildcards, so the two read routes share a pattern and dispatch inside workflowReadAction.
	httpx.Route(
		mux,
		"GET "+initialRoute+"/{workflowId}/{action}",
		httpx.Handler(workflowReadAction),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/create",
		httpx.Handler(createWorkflow),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/update",
		httpx.Handler(updateWorkflow),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/delete/{workflowId}",
		httpx.Handler(deleteWorkflow),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelDelete),
	)

	// Same overlap reason: /{workflowId}/run, /draft and /publish share a pattern; /delete/{workflowId} stays more specific.
	httpx.Route(
		mux,
		"POST "+initialRoute+"/{workflowId}/{action}",
		httpx.Handler(workflowAction),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/test",
		httpx.Handler(testWorkflow),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/runs/all",
		httpx.Handler(listRuns),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/runs/one/{runId}",
		httpx.Handler(getRun),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/runs/{runId}/retry",
		httpx.Handler(retryRun),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/runs/{runId}/cancel",
		httpx.Handler(cancelRun),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/runs/{runId}/nodes/{nodeId}/retry",
		httpx.Handler(retryRunNode),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/runs/one/{runId}/nodes",
		httpx.Handler(listRunNodes),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/templates/all",
		httpx.Handler(listTemplates),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/analytics/all",
		httpx.Handler(getWorkflowAnalytics),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/{workflowId}/versions/{versionId}/rollback",
		httpx.Handler(rollbackWorkflowVersion),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/templates/{templateId}/create",
		httpx.Handler(createFromTemplate),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelCreate),
	)
}

// workflowReadAction dispatches reads sharing one mux pattern; "one" wins first, mirroring Fiber's route order.
func workflowReadAction(w http.ResponseWriter, r *http.Request) error {
	if r.PathValue("workflowId") == "one" {
		r.SetPathValue("workflowId", r.PathValue("action"))
		return getWorkflow(w, r)
	}
	if r.PathValue("action") == "versions" {
		return listWorkflowVersions(w, r)
	}
	return httpx.NewError(http.StatusNotFound)
}

// workflowAction dispatches {workflowId}/<action> writes sharing one mux pattern; delete has its own route.
func workflowAction(w http.ResponseWriter, r *http.Request) error {
	switch r.PathValue("action") {
	case "run":
		return runWorkflow(w, r)
	case "draft":
		return saveWorkflowDraft(w, r)
	case "publish":
		return publishWorkflow(w, r)
	}
	return httpx.NewError(http.StatusNotFound)
}
