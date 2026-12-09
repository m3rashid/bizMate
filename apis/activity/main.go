package activity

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
		permissions.CheckPermissionMiddleware(repository.ActivityObjectType, repository.PermissionLevelRead),
		paginateWorkspaceActivity,
	)

	app.Get(
		initialRoute+"/export",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.ActivityObjectType, repository.PermissionLevelExport),
		exportWorkspaceActivity,
	)

	app.Get(
		initialRoute+"/user/:email/all",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.ActivityObjectType, repository.PermissionLevelRead),
		paginateSingleUserActivity,
	)
}
