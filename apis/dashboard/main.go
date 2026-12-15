package dashboard

import (
	"net/http"

	"bizMate/utils"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	utils.Route(
		mux,
		"GET "+initialRoute+"/workspace-home",
		utils.Handler(getWorkspaceDashboard),
		utils.CheckAuthWithWorkspace,
	)
}
