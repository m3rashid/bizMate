package activity

import (
	"net/http"

	"bizMate/internal/api/permissions"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	httpx.Route(
		mux,
		"GET "+initialRoute+"/all",
		httpx.Handler(paginateWorkspaceActivity),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.ActivityObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/export",
		httpx.Handler(exportWorkspaceActivity),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.ActivityObjectType, repository.PermissionLevelExport),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/user/{email}/all",
		httpx.Handler(paginateSingleUserActivity),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.ActivityObjectType, repository.PermissionLevelRead),
	)
}
