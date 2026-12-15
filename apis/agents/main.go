package agents

import (
	"net/http"

	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	utils.Route(mux, "POST "+initialRoute+"/create", utils.Handler(createAgent),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelCreate))

	utils.Route(mux, "GET "+initialRoute+"/all", utils.Handler(listAgents),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "GET "+initialRoute+"/one/{agentId}", utils.Handler(getAgent),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	// managing an agent you own needs only read (ownership is the gate);
	// updating someone else's needs the manage level (update)
	utils.Route(mux, "POST "+initialRoute+"/one/{agentId}/status", utils.Handler(updateAgentStatus),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/one/{agentId}/scopes", utils.Handler(updateAgentScopes),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/one/{agentId}/runs", utils.Handler(createAgentRun),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "GET "+initialRoute+"/one/{agentId}/runs", utils.Handler(listAgentRuns),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "GET "+initialRoute+"/runs/{runId}", utils.Handler(getAgentRun),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "GET "+initialRoute+"/runs/{runId}/stream", utils.Handler(streamAgentRun),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/runs/{runId}/cancel", utils.Handler(cancelAgentRun),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "GET "+initialRoute+"/approvals/all", utils.Handler(listApprovals),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "GET "+initialRoute+"/approvals/one/{approvalId}", utils.Handler(getApproval),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/approvals/one/{approvalId}/decide", utils.Handler(decideApproval),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/actions/one/{actionId}/undo", utils.Handler(undoAction),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/runs/{runId}/undo", utils.Handler(undoRun),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/one/{agentId}/schedules", utils.Handler(createAgentSchedule),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "GET "+initialRoute+"/one/{agentId}/schedules", utils.Handler(listAgentSchedules),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/one/{agentId}/schedules/{scheduleId}/delete", utils.Handler(deleteAgentSchedule),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "GET "+initialRoute+"/connections/all", utils.Handler(listConnections),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/connections/one/{connectionId}/revoke", utils.Handler(revokeConnection),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/connections/one/{connectionId}/approve", utils.Handler(approveConnection),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelUpdate))

	utils.Route(mux, "GET "+initialRoute+"/usage", utils.Handler(getUsage),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/usage/allowance", utils.Handler(updateAllowance),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelUpdate))

	utils.Route(mux, "POST "+initialRoute+"/usage/request", utils.Handler(requestBudget),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.AgentObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "GET "+initialRoute+"/settings/clients", utils.Handler(getExternalClients),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/settings/clients/allow", utils.Handler(allowClient),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate))

	utils.Route(mux, "POST "+initialRoute+"/settings/clients/remove", utils.Handler(removeAllowedClient),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate))

	utils.Route(mux, "POST "+initialRoute+"/settings/clients/{clientId}/approve", utils.Handler(approvePendingClient),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate))

	utils.Route(mux, "POST "+initialRoute+"/settings/clients/{clientId}/reject", utils.Handler(rejectPendingClient),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate))

	utils.Route(mux, "GET "+initialRoute+"/settings/policy", utils.Handler(getWorkspacePolicy),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelRead))

	utils.Route(mux, "POST "+initialRoute+"/settings/policy", utils.Handler(updateWorkspacePolicy),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.WorkspaceObjectType, repository.PermissionLevelUpdate))
}
