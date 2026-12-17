package dashboard

import (
	"net/http"

	"bizMate/authn"
	"bizMate/httpx"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	httpx.Route(
		mux,
		"GET "+initialRoute+"/workspace-home",
		httpx.Handler(getWorkspaceDashboard),
		authn.CheckAuthWithWorkspace,
	)
}
