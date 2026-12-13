package workflows

import (
	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

func Setup(initialRoute string, app *fiber.App) {
	app.Get(
		initialRoute+"/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelRead),
		listWorkflows,
	)

	app.Get(
		initialRoute+"/meta",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelRead),
		getWorkflowMeta,
	)

	app.Get(
		initialRoute+"/one/:workflowId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelRead),
		getWorkflow,
	)

	app.Post(
		initialRoute+"/create",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelCreate),
		createWorkflow,
	)

	app.Post(
		initialRoute+"/update",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
		updateWorkflow,
	)

	app.Post(
		initialRoute+"/delete/:workflowId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelDelete),
		deleteWorkflow,
	)

	app.Post(
		initialRoute+"/:workflowId/run",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
		runWorkflow,
	)

	app.Post(
		initialRoute+"/test",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
		testWorkflow,
	)

	app.Get(
		initialRoute+"/runs/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelRead),
		listRuns,
	)

	app.Get(
		initialRoute+"/runs/one/:runId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelRead),
		getRun,
	)

	app.Post(
		initialRoute+"/runs/:runId/retry",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
		retryRun,
	)

	app.Post(
		initialRoute+"/runs/:runId/cancel",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
		cancelRun,
	)

	app.Post(
		initialRoute+"/runs/:runId/nodes/:nodeId/retry",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
		retryRunNode,
	)

	app.Get(
		initialRoute+"/runs/one/:runId/nodes",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelRead),
		listRunNodes,
	)

	app.Get(
		initialRoute+"/templates/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelRead),
		listTemplates,
	)

	app.Get(
		initialRoute+"/analytics/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelRead),
		getWorkflowAnalytics,
	)

	app.Post(
		initialRoute+"/:workflowId/draft",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
		saveWorkflowDraft,
	)

	app.Post(
		initialRoute+"/:workflowId/publish",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
		publishWorkflow,
	)

	app.Get(
		initialRoute+"/:workflowId/versions",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelRead),
		listWorkflowVersions,
	)

	app.Post(
		initialRoute+"/:workflowId/versions/:versionId/rollback",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelUpdate),
		rollbackWorkflowVersion,
	)

	app.Post(
		initialRoute+"/templates/:templateId/create",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.WorkflowObjectType, repository.PermissionLevelCreate),
		createFromTemplate,
	)
}
