package projects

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
		permissions.CheckPermissionMiddleware(repository.ProjectObjectType, repository.PermissionLevelRead),
		paginateProjects,
	)

	app.Get(
		initialRoute+"/one/:projectId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.ProjectObjectType, repository.PermissionLevelRead),
		getProject,
	)

	app.Post(
		initialRoute+"/create",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.ProjectObjectType, repository.PermissionLevelCreate),
		createProject,
	)

	app.Post(
		initialRoute+"/update",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.ProjectObjectType, repository.PermissionLevelUpdate),
		updateProject,
	)

	app.Post(
		initialRoute+"/delete/:projectId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.ProjectObjectType, repository.PermissionLevelDelete),
		deleteProject,
	)
}
