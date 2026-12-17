package permissions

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
		httpx.Handler(getUserPermissions),
		authn.CheckAuthWithWorkspace,
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/user-roles/{userId}/all",
		httpx.Handler(getUserRoles),
		authn.CheckAuthWithWorkspace,
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/user-bare-permissions/{userId}/all",
		httpx.Handler(getUserBarePermissionsOnly),
		authn.CheckAuthWithWorkspace,
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/roles/all",
		httpx.Handler(getAllRolesByWorkspaceId),
		authn.CheckAuthWithWorkspace,
	)

	httpx.Route(
		mux,
		"GET "+initialRoute+"/roles/one/{roleId}",
		httpx.Handler(getRoleById),
		authn.CheckAuthWithWorkspace,
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/roles/create",
		httpx.Handler(createRole),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.RoleObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/roles/update",
		httpx.Handler(updateRole),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.RoleObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/roles/delete",
		httpx.Handler(deleteRole),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.RoleObjectType, repository.PermissionLevelDelete),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/roles/add-user",
		httpx.Handler(addUserToRole),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.PermissionObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/roles/remove-user",
		httpx.Handler(removeUserFromRole),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.RoleObjectType, repository.PermissionLevelDelete),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/add-bare-permission",
		httpx.Handler(addBarePermissionToUser),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.PermissionObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/remove-bare-permission",
		httpx.Handler(removeBarePermissionFromUser),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.PermissionObjectType, repository.PermissionLevelDelete),
	)
}
