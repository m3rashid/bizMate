package export

import (
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

func Setup(initialRoute string, app *fiber.App) {
	// per-table permission checks (the object type depends on the request)
	// run inside the handlers
	app.Post(
		initialRoute+"/table",
		utils.CheckAuthMiddlewareWithWorkspace,
		exportTable,
	)

	app.Post(initialRoute+"/table-fields", utils.CheckAuthMiddlewareWithWorkspace, getExportTableFields)
}
