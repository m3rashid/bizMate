package activity

import (
	"net/http"

	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/httpx"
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
