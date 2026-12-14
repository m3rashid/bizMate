package oauth

import (
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

func Setup(app *fiber.App) {
	app.Get("/.well-known/oauth-protected-resource", protectedResourceMetadata)
	app.Get("/.well-known/oauth-authorization-server", authorizationServerMetadata)

	app.Get("/oauth/authorize", utils.CheckAuthMiddlewareWithoutWorkspace, getAuthorize)
	app.Post("/oauth/authorize", utils.CheckAuthMiddlewareWithoutWorkspace, decideAuthorize)
	app.Post("/oauth/token", token)
	app.Post("/oauth/register", registerClient)
	app.Post("/oauth/revoke", revokeToken)
}
