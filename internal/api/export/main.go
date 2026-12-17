package export

import (
	"net/http"

	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	// per-table permission checks (the object type depends on the request) run inside the handlers
	httpx.Route(mux, "POST "+initialRoute+"/table", httpx.Handler(exportTable), authn.CheckAuthWithWorkspace)

	httpx.Route(mux, "POST "+initialRoute+"/table-fields", httpx.Handler(getExportTableFields), authn.CheckAuthWithWorkspace)
}
