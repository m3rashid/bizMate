package workflows

import (
	"net/http"

	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	utils.Route(
		mux,
		"GET "+initialRoute+"/all",
		utils.Handler(listWorkflows),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/meta",
		utils.Handler(getWorkflowMeta),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	// ServeMux rejects overlapping wildcard patterns that Fiber resolved by
	// registration order, so the /one/{workflowId} and /{workflowId}/versions
	// reads share a pattern and dispatch inside workflowReadAction.
	utils.Route(
		mux,
		"GET "+initialRoute+"/{workflowId}/{action}",
		utils.Handler(workflowReadAction),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/create",
		utils.Handler(createWorkflow),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelCreate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/update",
		utils.Handler(updateWorkflow),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/delete/{workflowId}",
		utils.Handler(deleteWorkflow),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelDelete),
	)

	// Same overlap reason as the read group: /{workflowId}/run, /draft and
	// /publish share a pattern; /delete/{workflowId} stays more specific.
	utils.Route(
		mux,
		"POST "+initialRoute+"/{workflowId}/{action}",
		utils.Handler(workflowAction),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/test",
		utils.Handler(testWorkflow),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/runs/all",
		utils.Handler(listRuns),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/runs/one/{runId}",
		utils.Handler(getRun),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/runs/{runId}/retry",
		utils.Handler(retryRun),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/runs/{runId}/cancel",
		utils.Handler(cancelRun),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/runs/{runId}/nodes/{nodeId}/retry",
		utils.Handler(retryRunNode),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/runs/one/{runId}/nodes",
		utils.Handler(listRunNodes),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/templates/all",
		utils.Handler(listTemplates),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/analytics/all",
		utils.Handler(getWorkflowAnalytics),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/{workflowId}/versions/{versionId}/rollback",
		utils.Handler(rollbackWorkflowVersion),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/templates/{templateId}/create",
		utils.Handler(createFromTemplate),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkflowObjectType, repository.PermissionLevelCreate),
	)
}

// workflowReadAction dispatches the reads that share one mux pattern. "one"
// wins first, mirroring the Fiber registration order of /one/:workflowId
// before /:workflowId/versions.
func workflowReadAction(w http.ResponseWriter, r *http.Request) error {
	if r.PathValue("workflowId") == "one" {
		r.SetPathValue("workflowId", r.PathValue("action"))
		return getWorkflow(w, r)
	}
	if r.PathValue("action") == "versions" {
		return listWorkflowVersions(w, r)
	}
	return utils.NewError(http.StatusNotFound)
}

// workflowAction dispatches the {workflowId}/<action> writes that share one
// mux pattern; "delete" paths are claimed by the more specific delete route.
func workflowAction(w http.ResponseWriter, r *http.Request) error {
	switch r.PathValue("action") {
	case "run":
		return runWorkflow(w, r)
	case "draft":
		return saveWorkflowDraft(w, r)
	case "publish":
		return publishWorkflow(w, r)
	}
	return utils.NewError(http.StatusNotFound)
}
