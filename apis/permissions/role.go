package permissions

import (
	"context"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/mailer"
	"bizMate/repository"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

	"github.com/google/uuid"
)

func createRole(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())

	reqBody := contracts.CreateRoleReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			create_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	if hasObjectScopedPermissions(reqBody.Permissions) {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Object-specific permissions are not supported"))
	}
	if err := requireCanGrant(r.Context(), userId, workspaceId, reqBody.Permissions); err != nil {
		return err
	}

	uuidv7, err := utils.GenerateUuidV7()
	if err != nil {
		go utils.LogError(
			create_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	if err := queries.CreateRole(r.Context(), repository.CreateRoleParams{
		ID:          uuidv7,
		Name:        reqBody.Name,
		Description: &reqBody.Description,
		WorkspaceID: workspaceId,
		Permissions: reqBody.Permissions,
		CreatedByID: userId,
	}); err != nil {
		go utils.LogError(
			create_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(
		create_role,
		userEmail,
		workspaceId,
		repository.RoleObjectType,
		repository.LogData{
			"role_name": reqBody.Name,
		},
	)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Role created successfully")))
	return nil
}

func getRoleById(w http.ResponseWriter, r *http.Request) error {
	roleId := r.PathValue("roleId")
	if roleId == "" {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Role ID is required"))
	}

	roleIdUuidV7, err := utils.StringToUuid(roleId)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Role ID"))
	}

	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	role, err := queries.GetRoleById(r.Context(), repository.GetRoleByIdParams{
		WorkspaceID: workspaceId,
		ID:          roleIdUuidV7,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(localizeDefaultRole(r.Context(), role), i18n.ToLocalStringCtx(r.Context(), "Got role successfully")))
	return nil
}

func getAllRolesByWorkspaceId(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())

	paginationRes := utils.PaginationResponse[contracts.Role]{}
	if err := paginationRes.ParseQueryHTTP(r, 50); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Incorrect Parameters"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	roles, err := queries.GetAllRolesByWorkspaceId(r.Context(), workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	localizedRoles := make([]contracts.Role, len(roles))
	for i := range roles {
		localizedRoles[i] = localizeDefaultRole(r.Context(), roles[i])
	}
	paginationRes.Docs = localizedRoles
	rolesCount, err := queries.GetRolesByWorkspaceIdCount(r.Context(), workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	paginationRes.TotalDocs = rolesCount
	paginationRes.BuildPaginationResponse()

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "Got roles successfully")))
	return nil
}

func updateRole(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())

	reqBody := contracts.UpdateRoleReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			update_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}
	if hasObjectScopedPermissions(reqBody.Permissions) {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Object-specific permissions are not supported"))
	}
	if err := requireCanGrant(r.Context(), userId, workspaceId, reqBody.Permissions); err != nil {
		return err
	}

	if reqBody.RoleId == uuid.Nil {
		go utils.LogError(
			update_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": "Invalid Role ID",
			},
		)
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Role ID"))
	}
	// a Role:Update holder must not be able to rewrite a role that grants
	// more than they hold themselves
	if err := requireCanChangeRole(r.Context(), userId, workspaceId, reqBody.RoleId); err != nil {
		return err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	if err := queries.UpdateRole(r.Context(), repository.UpdateRoleParams{
		ID:          reqBody.RoleId,
		Name:        reqBody.Name,
		Description: &reqBody.Description,
		Permissions: reqBody.Permissions,
		WorkspaceID: workspaceId,
	}); err != nil {
		go utils.LogError(
			update_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(
		update_role,
		userEmail,
		workspaceId,
		repository.RoleObjectType,
		repository.LogData{
			"role_id": reqBody.RoleId.String(),
		},
	)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Role updated successfully")))
	return nil
}

func deleteRole(w http.ResponseWriter, r *http.Request) error {
	callerId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())

	reqBody := contracts.DeleteRoleReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			delete_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	if reqBody.RoleId == uuid.Nil {
		go utils.LogError(
			delete_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": "Invalid Role ID",
			},
		)
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Role ID"))
	}
	if err := requireCanChangeRole(r.Context(), callerId, workspaceId, reqBody.RoleId); err != nil {
		return err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	// role holders lose the role's permissions: drop their cached sets too
	roleUsers, _ := queries.GetRoleUsers(r.Context(), repository.GetRoleUsersParams{RoleID: reqBody.RoleId, WorkspaceID: workspaceId})

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	// the join rows carry an FK to the role: delete them first or the role delete fails
	if err := txQueries.RemoveAllUsersFromRole(r.Context(), repository.RemoveAllUsersFromRoleParams{RoleID: reqBody.RoleId, WorkspaceID: workspaceId}); err != nil {
		go utils.LogError(delete_role, userEmail, workspaceId, repository.RoleObjectType, repository.LogData{"error": err.Error()})
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := txQueries.DeleteRole(r.Context(), repository.DeleteRoleParams{
		WorkspaceID: workspaceId,
		ID:          reqBody.RoleId,
	}); err != nil {
		go utils.LogError(
			delete_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	for _, roleUser := range roleUsers {
		permissionservice.InvalidateUserPermissions(roleUser.UserID, workspaceId)
	}

	go utils.LogInfo(
		delete_role,
		userEmail,
		workspaceId,
		repository.RoleObjectType,
		repository.LogData{
			"role_id": reqBody.RoleId.String(),
		},
	)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Role deleted successfully")))
	return nil
}

func addUserToRole(w http.ResponseWriter, r *http.Request) error {
	callerId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())

	reqBody := contracts.AddRemoveUserToRoleReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			add_user_to_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	if reqBody.RoleId == uuid.Nil || reqBody.UserId == uuid.Nil {
		go utils.LogError(
			add_user_to_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": "Invalid Role ID or User ID",
			},
		)
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Role ID or User ID"))
	}
	// joining a role is a grant of everything the role carries: another member
	// must do it for you, and only within permissions they hold themselves
	if reqBody.UserId == callerId {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Another member must assign roles to you"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	role, err := queries.GetRoleById(r.Context(), repository.GetRoleByIdParams{
		WorkspaceID: workspaceId,
		ID:          reqBody.RoleId,
	})
	if err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown role"))
	}
	if err := requireCanGrant(r.Context(), callerId, workspaceId, role.Permissions); err != nil {
		return err
	}
	rowsAffected, err := queries.AddUserToRole(r.Context(), repository.AddUserToRoleParams{
		UserID:      reqBody.UserId,
		RoleID:      reqBody.RoleId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		go utils.LogError(
			add_user_to_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusInternalServerError)
	}
	if rowsAffected == 0 {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User and role must belong to this workspace"))
	}
	permissionservice.InvalidateUserPermissions(reqBody.UserId, workspaceId)

	go utils.LogInfo(
		add_user_to_role,
		userEmail,
		workspaceId,
		repository.RoleObjectType,
		repository.LogData{
			"role_id": reqBody.RoleId.String(),
			"user_id": reqBody.UserId.String(),
		},
	)
	go notifyRolesUpdate(queries, workspaceId, reqBody.UserId, add_user_to_role)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "User added to role successfully")))
	return nil
}

func removeUserFromRole(w http.ResponseWriter, r *http.Request) error {
	callerId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())

	reqBody := contracts.AddRemoveUserToRoleReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			remove_user_from_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	if reqBody.RoleId == uuid.Nil || reqBody.UserId == uuid.Nil {
		go utils.LogError(
			remove_user_from_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": "Invalid Role ID or User ID",
			},
		)
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Role ID or User ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	// removing a member strips their role powers: symmetric to granting, the
	// caller must hold what the role carries (a member can always leave
	// themselves — they already hold its permissions)
	role, err := queries.GetRoleById(r.Context(), repository.GetRoleByIdParams{
		WorkspaceID: workspaceId,
		ID:          reqBody.RoleId,
	})
	if err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown role"))
	}
	if err := requireCanGrant(r.Context(), callerId, workspaceId, role.Permissions); err != nil {
		return err
	}
	if err := queries.RemoveUserFromRole(r.Context(), repository.RemoveUserFromRoleParams{
		UserID:      reqBody.UserId,
		RoleID:      reqBody.RoleId,
		WorkspaceID: workspaceId,
	}); err != nil {
		go utils.LogError(
			remove_user_from_role,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusInternalServerError)
	}
	permissionservice.InvalidateUserPermissions(reqBody.UserId, workspaceId)

	go utils.LogInfo(
		remove_user_from_role,
		userEmail,
		workspaceId,
		repository.RoleObjectType,
		repository.LogData{
			"role_id": reqBody.RoleId.String(),
			"user_id": reqBody.UserId.String(),
		},
	)
	go notifyRolesUpdate(queries, workspaceId, reqBody.UserId, remove_user_from_role)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "User removed from role successfully")))
	return nil
}

func addBarePermissionToUser(w http.ResponseWriter, r *http.Request) error {
	callerId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())

	reqBody := contracts.AddBarePermissionReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			add_bare_permission_to_user,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	if reqBody.UserId == uuid.Nil {
		go utils.LogError(
			add_bare_permission_to_user,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": "Invalid User ID",
			},
		)
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid User ID"))
	}

	if reqBody.Level <= 0 || reqBody.Level&^repository.PermissionLevelAll != 0 {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid permission level"))
	}
	if reqBody.ObjectId != uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Object-specific permissions are not supported"))
	}
	// a bare permission is a grant: you cannot raise yourself, and you may
	// only grant what you already hold
	if reqBody.UserId == callerId {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Another member must grant this to you"))
	}
	if err := requireCanGrant(r.Context(), callerId, workspaceId, repository.RolePermissions{{
		ObjectType: reqBody.ObjectType,
		ObjectID:   reqBody.ObjectId,
		Level:      reqBody.Level,
	}}); err != nil {
		return err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	// bare permissions are only meaningful for members: refuse non-members
	// instead of silently creating permissions for users outside this workspace
	if member, err := queries.IsUserWorkspaceMember(r.Context(), repository.IsUserWorkspaceMemberParams{
		UserID:      reqBody.UserId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	} else if !member {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User is not a member of this workspace"))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := queries.AddBarePermissionToUser(r.Context(), repository.AddBarePermissionToUserParams{
		ID:          id,
		UserID:      reqBody.UserId,
		WorkspaceID: workspaceId,
		ObjectType:  reqBody.ObjectType,
		ObjectID:    reqBody.ObjectId,
		Level:       reqBody.Level,
	}); err != nil {
		go utils.LogError(
			add_bare_permission_to_user,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusInternalServerError)
	}
	permissionservice.InvalidateUserPermissions(reqBody.UserId, workspaceId)

	go utils.LogInfo(
		add_bare_permission_to_user,
		userEmail,
		workspaceId,
		repository.RoleObjectType,
		repository.LogData{
			"user_id":     reqBody.UserId.String(),
			"object_id":   reqBody.ObjectId.String(),
			"object_type": reqBody.ObjectType,
			"level":       reqBody.Level,
		},
	)
	go notifyBarePermissionsUpdate(queries, workspaceId, reqBody.UserId, add_bare_permission_to_user)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Permission added successfully")))
	return nil
}

func removeBarePermissionFromUser(w http.ResponseWriter, r *http.Request) error {
	callerId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	userEmail := utils.UserEmailFromContext(r.Context())

	reqBody := contracts.AddBarePermissionReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		go utils.LogError(
			remove_bare_permission_from_user,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	if reqBody.UserId == uuid.Nil {
		go utils.LogError(
			remove_bare_permission_from_user,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": "Invalid User ID",
			},
		)
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid User ID"))
	}

	if reqBody.Level <= 0 || reqBody.Level&^repository.PermissionLevelAll != 0 {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid permission level"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	// stripping someone else's permission needs the same power as granting it
	// (a user can always remove their own — they hold it by definition)
	if err := requireCanGrant(r.Context(), callerId, workspaceId, repository.RolePermissions{{
		ObjectType: reqBody.ObjectType,
		ObjectID:   reqBody.ObjectId,
		Level:      reqBody.Level,
	}}); err != nil {
		return err
	}

	queries := repository.New(pgConn)
	// bare permissions are only meaningful for members: refuse non-members
	// instead of silently creating permissions for users outside this workspace
	if member, err := queries.IsUserWorkspaceMember(r.Context(), repository.IsUserWorkspaceMemberParams{
		UserID:      reqBody.UserId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	} else if !member {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User is not a member of this workspace"))
	}

	if err := queries.RemoveBarePermissionFromUser(r.Context(), repository.RemoveBarePermissionFromUserParams{
		UserID:      reqBody.UserId,
		WorkspaceID: workspaceId,
		Level:       reqBody.Level,
		ObjectType:  reqBody.ObjectType,
		ObjectID:    reqBody.ObjectId,
	}); err != nil {
		go utils.LogError(
			remove_bare_permission_from_user,
			userEmail,
			workspaceId,
			repository.RoleObjectType,
			repository.LogData{
				"error": err.Error(),
			},
		)
		return utils.NewError(http.StatusInternalServerError)
	}
	permissionservice.InvalidateUserPermissions(reqBody.UserId, workspaceId)

	go utils.LogInfo(
		remove_bare_permission_from_user,
		userEmail,
		workspaceId,
		repository.RoleObjectType,
		repository.LogData{
			"user_id":     reqBody.UserId.String(),
			"object_id":   reqBody.ObjectId.String(),
			"object_type": reqBody.ObjectType,
			"level":       reqBody.Level,
		},
	)
	go notifyBarePermissionsUpdate(queries, workspaceId, reqBody.UserId, remove_bare_permission_from_user)
	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Permission removed successfully")))
	return nil
}

func getUserRoles(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	userId := r.PathValue("userId")
	if userId == "" {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User ID is required"))
	}

	userIdUuidV7, err := utils.StringToUuid(userId)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid User ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	roles, err := queries.GetRolesByUserId(
		r.Context(),
		repository.GetRolesByUserIdParams{
			UserID:      userIdUuidV7,
			WorkspaceID: workspaceId,
		},
	)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	localizedRoles := make([]contracts.Role, len(roles))
	for i := range roles {
		localizedRoles[i] = localizeDefaultRole(r.Context(), roles[i])
	}
	utils.SendJSON(w, http.StatusOK, utils.SendResponse(localizedRoles, i18n.ToLocalStringCtx(r.Context(), "Roles found successfully")))
	return nil
}

// notifyRolesUpdate emails the user their current roles after a change;
// best-effort — failures are logged, never fatal to the request.
func notifyRolesUpdate(queries *repository.Queries, workspaceId, userId uuid.UUID, event string) {
	ctx := context.Background()
	user, err := queries.GetUserById(ctx, userId)
	if err != nil {
		utils.LogError(event, "", workspaceId, repository.RoleObjectType, repository.LogData{"error": err.Error()})
		return
	}
	workspace, err := queries.GetWorkspaceById(ctx, workspaceId)
	if err != nil {
		utils.LogError(event, user.Email, workspaceId, repository.RoleObjectType, repository.LogData{"error": err.Error()})
		return
	}
	roles, err := queries.GetRolesByUserId(ctx, repository.GetRolesByUserIdParams{UserID: userId, WorkspaceID: workspaceId})
	if err != nil {
		utils.LogError(event, user.Email, workspaceId, repository.RoleObjectType, repository.LogData{"error": err.Error()})
		return
	}
	roleNames := []string{}
	for _, role := range roles {
		name := role.Name
		if name == "Member" {
			name = i18n.ToLocalStringInLang(user.Locale, "Member", nil)
		}
		roleNames = append(roleNames, name)
	}
	if err := mailer.Enqueue(ctx, queries, mailer.EmailRolesUpdateToUser(user.Locale, user.Email, user.Name, workspace.Name, roleNames)); err != nil {
		utils.LogError(event, user.Email, workspaceId, repository.RoleObjectType, repository.LogData{"error": err.Error()})
	}
}

// notifyBarePermissionsUpdate emails the user their current bare permissions
// after a change; best-effort — failures are logged, never fatal to the request.
func notifyBarePermissionsUpdate(queries *repository.Queries, workspaceId, userId uuid.UUID, event string) {
	ctx := context.Background()
	user, err := queries.GetUserById(ctx, userId)
	if err != nil {
		utils.LogError(event, "", workspaceId, repository.RoleObjectType, repository.LogData{"error": err.Error()})
		return
	}
	workspace, err := queries.GetWorkspaceById(ctx, workspaceId)
	if err != nil {
		utils.LogError(event, user.Email, workspaceId, repository.RoleObjectType, repository.LogData{"error": err.Error()})
		return
	}
	barePermissions, err := queries.GetUserBarePermissions(ctx, repository.GetUserBarePermissionsParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		utils.LogError(event, user.Email, workspaceId, repository.RoleObjectType, repository.LogData{"error": err.Error()})
		return
	}
	if err := mailer.Enqueue(ctx, queries, mailer.EmailPermissionsUpdateToUser(user.Locale, user.Email, user.Name, workspace.Name, barePermissions)); err != nil {
		utils.LogError(event, user.Email, workspaceId, repository.RoleObjectType, repository.LogData{"error": err.Error()})
	}
}
