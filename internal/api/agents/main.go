package agents

import (
	"net/http"

	"bizMate/internal/api/permissions"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	httpx.Route(mux, "POST "+initialRoute+"/create", httpx.Handler(createAgent),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelCreate))

	httpx.Route(mux, "GET "+initialRoute+"/all", httpx.Handler(listAgents),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "GET "+initialRoute+"/one/{agentId}", httpx.Handler(getAgent),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	// managing your own agent needs only read (ownership is the gate); someone else's needs manage (update).
	httpx.Route(mux, "POST "+initialRoute+"/one/{agentId}/status", httpx.Handler(updateAgentStatus),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/one/{agentId}/scopes", httpx.Handler(updateAgentScopes),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/one/{agentId}/runs", httpx.Handler(createAgentRun),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "GET "+initialRoute+"/one/{agentId}/runs", httpx.Handler(listAgentRuns),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "GET "+initialRoute+"/runs/{runId}", httpx.Handler(getAgentRun),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "GET "+initialRoute+"/runs/{runId}/stream", httpx.Handler(streamAgentRun),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/runs/{runId}/cancel", httpx.Handler(cancelAgentRun),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "GET "+initialRoute+"/approvals/all", httpx.Handler(listApprovals),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "GET "+initialRoute+"/approvals/one/{approvalId}", httpx.Handler(getApproval),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/approvals/one/{approvalId}/decide", httpx.Handler(decideApproval),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/actions/one/{actionId}/undo", httpx.Handler(undoAction),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/runs/{runId}/undo", httpx.Handler(undoRun),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/one/{agentId}/schedules", httpx.Handler(createAgentSchedule),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "GET "+initialRoute+"/one/{agentId}/schedules", httpx.Handler(listAgentSchedules),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/one/{agentId}/schedules/{scheduleId}/delete", httpx.Handler(deleteAgentSchedule),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "GET "+initialRoute+"/connections/all", httpx.Handler(listConnections),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/connections/one/{connectionId}/revoke", httpx.Handler(revokeConnection),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/connections/one/{connectionId}/approve", httpx.Handler(approveConnection),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelUpdate))

	httpx.Route(mux, "GET "+initialRoute+"/usage", httpx.Handler(getUsage),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/usage/allowance", httpx.Handler(updateAllowance),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelUpdate))

	httpx.Route(mux, "POST "+initialRoute+"/usage/request", httpx.Handler(requestBudget),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "GET "+initialRoute+"/settings/clients", httpx.Handler(getExternalClients),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/settings/clients/allow", httpx.Handler(allowClient),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate))

	httpx.Route(mux, "POST "+initialRoute+"/settings/clients/remove", httpx.Handler(removeAllowedClient),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate))

	httpx.Route(mux, "POST "+initialRoute+"/settings/clients/{clientId}/approve", httpx.Handler(approvePendingClient),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate))

	httpx.Route(mux, "POST "+initialRoute+"/settings/clients/{clientId}/reject", httpx.Handler(rejectPendingClient),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate))

	httpx.Route(mux, "GET "+initialRoute+"/settings/policy", httpx.Handler(getWorkspacePolicy),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelRead))

	httpx.Route(mux, "POST "+initialRoute+"/settings/policy", httpx.Handler(updateWorkspacePolicy),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate))
}
