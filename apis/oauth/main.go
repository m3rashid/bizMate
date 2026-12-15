package oauth

import (
	"net/http"

	"bizMate/utils"
)

func SetupHTTP(mux *http.ServeMux) {
	utils.Route(mux, "GET /.well-known/oauth-protected-resource", utils.Handler(protectedResourceMetadata))
	utils.Route(mux, "GET /.well-known/oauth-authorization-server", utils.Handler(authorizationServerMetadata))

	utils.Route(mux, "GET /api/oauth/authorize", utils.Handler(getAuthorize), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST /api/oauth/authorize", utils.Handler(decideAuthorize), utils.CheckAuthWithoutWorkspace)
	utils.Route(mux, "POST /api/oauth/token", utils.Handler(token))
	utils.Route(mux, "POST /api/oauth/register", utils.Handler(registerClient))
	utils.Route(mux, "POST /api/oauth/revoke", utils.Handler(revokeToken))
}
