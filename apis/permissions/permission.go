package permissions

import (
	"context"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

	"github.com/google/uuid"
)

func permissionMatches(permission repository.SingleRolePermission, objectType repository.ObjectType, level repository.PermissionLevel) bool {
	return permission.ObjectID == uuid.Nil &&
		permission.ObjectType == objectType &&
		permission.Level&level != 0
}

func getUserBarePermissionsOnly(w http.ResponseWriter, r *http.Request) error {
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
	barePermissions, err := queries.GetUserBarePermissions(
		r.Context(),
		repository.GetUserBarePermissionsParams{
			UserID:      userIdUuidV7,
			WorkspaceID: workspaceId,
		},
	)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.BarePermissionsFromModels(barePermissions), i18n.ToLocalStringCtx(r.Context(), "Bare permissions fetched successfully")))
	return nil
}

func getUserPermissionsHelper(ctx context.Context, userId uuid.UUID, workspaceId uuid.UUID) (repository.RolePermissions, error) {
	return permissionservice.GetUserPermissions(ctx, userId, workspaceId)
}

func getUserPermissions(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	permissions, err := getUserPermissionsHelper(r.Context(), userId, workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.RolePermissionsFromModels(permissions), i18n.ToLocalStringCtx(r.Context(), "Permissions fetched successfully")))
	return nil
}
