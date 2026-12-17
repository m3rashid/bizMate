package projects

import (
	"net/http"

	"bizMate/internal/api/authz"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	httpx.Route(
		mux,
		"GET "+initialRoute+"/all",
		httpx.Handler(paginateProjects),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.ProjectObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/one/{projectId}",
		httpx.Handler(getProject),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.ProjectObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/create",
		httpx.Handler(createProject),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.ProjectObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/update",
		httpx.Handler(updateProject),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.ProjectObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/delete/{projectId}",
		httpx.Handler(deleteProject),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.ProjectObjectType, repository.PermissionLevelDelete),
	)
}
