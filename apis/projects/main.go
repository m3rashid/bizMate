package projects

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
		utils.Handler(paginateProjects),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.ProjectObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/one/{projectId}",
		utils.Handler(getProject),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.ProjectObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/create",
		utils.Handler(createProject),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.ProjectObjectType, repository.PermissionLevelCreate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/update",
		utils.Handler(updateProject),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.ProjectObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/delete/{projectId}",
		utils.Handler(deleteProject),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.ProjectObjectType, repository.PermissionLevelDelete),
	)
}
