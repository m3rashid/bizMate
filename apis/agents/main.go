package agents

import (
	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

func Setup(initialRoute string, app *fiber.App) {
	app.Post(
		initialRoute+"/create",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelCreate),
		createAgent,
	)

	app.Get(
		initialRoute+"/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		listAgents,
	)

	app.Get(
		initialRoute+"/one/:agentId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		getAgent,
	)

	// managing an agent you own needs only read (ownership is the gate);
	// updating someone else's needs the manage level (update)
	app.Post(
		initialRoute+"/one/:agentId/status",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		updateAgentStatus,
	)

	app.Post(
		initialRoute+"/one/:agentId/scopes",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		updateAgentScopes,
	)

	app.Post(
		initialRoute+"/one/:agentId/runs",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		createAgentRun,
	)

	app.Get(
		initialRoute+"/one/:agentId/runs",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		listAgentRuns,
	)

	app.Get(
		initialRoute+"/runs/:runId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		getAgentRun,
	)

	app.Get(
		initialRoute+"/runs/:runId/stream",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		streamAgentRun,
	)

	app.Post(
		initialRoute+"/runs/:runId/cancel",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		cancelAgentRun,
	)

	app.Get(
		initialRoute+"/approvals/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		listApprovals,
	)

	app.Get(
		initialRoute+"/approvals/one/:approvalId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		getApproval,
	)

	app.Post(
		initialRoute+"/approvals/one/:approvalId/decide",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		decideApproval,
	)

	app.Post(
		initialRoute+"/actions/one/:actionId/undo",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		undoAction,
	)

	app.Post(
		initialRoute+"/runs/:runId/undo",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		undoRun,
	)

	app.Post(
		initialRoute+"/one/:agentId/schedules",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		createAgentSchedule,
	)

	app.Get(
		initialRoute+"/one/:agentId/schedules",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		listAgentSchedules,
	)

	app.Post(
		initialRoute+"/one/:agentId/schedules/:scheduleId/delete",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		deleteAgentSchedule,
	)

	app.Get(
		initialRoute+"/connections/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		listConnections,
	)

	app.Post(
		initialRoute+"/connections/one/:connectionId/revoke",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		revokeConnection,
	)

	app.Post(
		initialRoute+"/connections/one/:connectionId/approve",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelUpdate),
		approveConnection,
	)

	app.Get(
		initialRoute+"/usage",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		getUsage,
	)

	app.Post(
		initialRoute+"/usage/allowance",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelUpdate),
		updateAllowance,
	)

	app.Post(
		initialRoute+"/usage/request",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.AgentObjectType, repository.PermissionLevelRead),
		requestBudget,
	)

	app.Get(
		initialRoute+"/settings/clients",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceObjectType, repository.PermissionLevelRead),
		getExternalClients,
	)

	app.Post(
		initialRoute+"/settings/clients/allow",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceObjectType, repository.PermissionLevelUpdate),
		allowClient,
	)

	app.Post(
		initialRoute+"/settings/clients/remove",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceObjectType, repository.PermissionLevelUpdate),
		removeAllowedClient,
	)

	app.Post(
		initialRoute+"/settings/clients/:clientId/approve",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceObjectType, repository.PermissionLevelUpdate),
		approvePendingClient,
	)

	app.Post(
		initialRoute+"/settings/clients/:clientId/reject",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceObjectType, repository.PermissionLevelUpdate),
		rejectPendingClient,
	)

	app.Get(
		initialRoute+"/settings/policy",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceObjectType, repository.PermissionLevelRead),
		getWorkspacePolicy,
	)

	app.Post(
		initialRoute+"/settings/policy",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkspaceObjectType, repository.PermissionLevelUpdate),
		updateWorkspacePolicy,
	)
}
