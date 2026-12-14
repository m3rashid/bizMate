package oauth

import (
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

func Setup(app *fiber.App) {
	app.Get("/.well-known/oauth-protected-resource", protectedResourceMetadata)
	app.Get("/.well-known/oauth-authorization-server", authorizationServerMetadata)

	app.Get("/api/oauth/authorize", utils.CheckAuthMiddlewareWithoutWorkspace, getAuthorize)
	app.Post("/api/oauth/authorize", utils.CheckAuthMiddlewareWithoutWorkspace, decideAuthorize)
	app.Post("/api/oauth/token", token)
	app.Post("/api/oauth/register", registerClient)
	app.Post("/api/oauth/revoke", revokeToken)
}
