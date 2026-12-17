package dashboard

import (
	"net/http"

	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	httpx.Route(
		mux,
		"GET "+initialRoute+"/workspace-home",
		httpx.Handler(getWorkspaceDashboard),
		authn.CheckAuthWithWorkspace,
	)
}
