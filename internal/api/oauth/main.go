package oauth

import (
	"net/http"

	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
)

func SetupHTTP(mux *http.ServeMux) {
	httpx.Route(mux, "GET /.well-known/oauth-protected-resource", httpx.Handler(protectedResourceMetadata))
	httpx.Route(mux, "GET /.well-known/oauth-authorization-server", httpx.Handler(authorizationServerMetadata))

	httpx.Route(mux, "GET /api/oauth/authorize", httpx.Handler(getAuthorize), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST /api/oauth/authorize", httpx.Handler(decideAuthorize), authn.CheckAuthWithoutWorkspace)
	httpx.Route(mux, "POST /api/oauth/token", httpx.Handler(token))
	httpx.Route(mux, "POST /api/oauth/register", httpx.Handler(registerClient))
	httpx.Route(mux, "POST /api/oauth/revoke", httpx.Handler(revokeToken))
}
