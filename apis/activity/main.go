package activity

import (
	"net/http"

	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	utils.Route(
		mux,
		"GET "+initialRoute+"/all",
		utils.Handler(paginateWorkspaceActivity),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.ActivityObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/export",
		utils.Handler(exportWorkspaceActivity),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.ActivityObjectType, repository.PermissionLevelExport),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/user/{email}/all",
		utils.Handler(paginateSingleUserActivity),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.ActivityObjectType, repository.PermissionLevelRead),
	)
}
