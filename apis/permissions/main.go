package permissions

import (
	"net/http"

	"bizMate/repository"
	"bizMate/utils"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	utils.Route(
		mux,
		"GET "+initialRoute+"/all",
		utils.Handler(getUserPermissions),
		utils.CheckAuthWithWorkspace,
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/user-roles/{userId}/all",
		utils.Handler(getUserRoles),
		utils.CheckAuthWithWorkspace,
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/user-bare-permissions/{userId}/all",
		utils.Handler(getUserBarePermissionsOnly),
		utils.CheckAuthWithWorkspace,
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/roles/all",
		utils.Handler(getAllRolesByWorkspaceId),
		utils.CheckAuthWithWorkspace,
	)

	utils.Route(
		mux,
		"GET "+initialRoute+"/roles/one/{roleId}",
		utils.Handler(getRoleById),
		utils.CheckAuthWithWorkspace,
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/roles/create",
		utils.Handler(createRole),
		utils.CheckAuthWithWorkspace,
		CheckPermission(repository.RoleObjectType, repository.PermissionLevelCreate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/roles/update",
		utils.Handler(updateRole),
		utils.CheckAuthWithWorkspace,
		CheckPermission(repository.RoleObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/roles/delete",
		utils.Handler(deleteRole),
		utils.CheckAuthWithWorkspace,
		CheckPermission(repository.RoleObjectType, repository.PermissionLevelDelete),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/roles/add-user",
		utils.Handler(addUserToRole),
		utils.CheckAuthWithWorkspace,
		CheckPermission(repository.PermissionObjectType, repository.PermissionLevelCreate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/roles/remove-user",
		utils.Handler(removeUserFromRole),
		utils.CheckAuthWithWorkspace,
		CheckPermission(repository.RoleObjectType, repository.PermissionLevelDelete),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/add-bare-permission",
		utils.Handler(addBarePermissionToUser),
		utils.CheckAuthWithWorkspace,
		CheckPermission(repository.PermissionObjectType, repository.PermissionLevelCreate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/remove-bare-permission",
		utils.Handler(removeBarePermissionFromUser),
		utils.CheckAuthWithWorkspace,
		CheckPermission(repository.PermissionObjectType, repository.PermissionLevelDelete),
	)
}
