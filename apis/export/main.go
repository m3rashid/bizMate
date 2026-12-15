package export

import (
	"net/http"

	"bizMate/utils"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	// per-table permission checks (the object type depends on the request)
	// run inside the handlers
	utils.Route(mux, "POST "+initialRoute+"/table", utils.Handler(exportTable), utils.CheckAuthWithWorkspace)

	utils.Route(mux, "POST "+initialRoute+"/table-fields", utils.Handler(getExportTableFields), utils.CheckAuthWithWorkspace)
}
