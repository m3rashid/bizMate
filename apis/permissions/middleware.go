package permissions

import (
	"net/http"

	"bizMate/repository"
	permissionservice "bizMate/services/permissions"
	"bizMate/utils"

	"github.com/google/uuid"
)

// CheckPermission relies on the auth middleware having stored the identity in the request context.
func CheckPermission(
	objectType repository.ObjectType,
	permissionLevel repository.PermissionLevel,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, workspaceID := utils.UserAndWorkspaceIDsFromContext(r.Context())
			if userID == uuid.Nil || workspaceID == uuid.Nil {
				utils.WriteError(w, r, utils.NewError(http.StatusUnauthorized))
				return
			}

			permissions, err := permissionservice.GetUserPermissions(r.Context(), userID, workspaceID)
			if err != nil {
				utils.WriteError(w, r, utils.NewError(http.StatusInternalServerError))
				return
			}

			permitted := false
			for _, permission := range permissions {
				if permission.ObjectID == uuid.Nil && permission.ObjectType == repository.WorkspaceObjectType && permission.Level == repository.PermissionLevelAdmin {
					permitted = true
					break
				}
				if permissionMatches(permission, objectType, permissionLevel) {
					permitted = true
					break
				}
			}
			if permitted {
				next.ServeHTTP(w, r)
				return
			}
			utils.WriteError(w, r, utils.NewError(http.StatusForbidden))
		})
	}
}

// HasPermissionRequest is the net/http twin of HasPermission, for handlers checking inside the body (e.g. export).
func HasPermissionRequest(r *http.Request, objectType repository.ObjectType, level repository.PermissionLevel) bool {
	userID, workspaceID := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userID == uuid.Nil || workspaceID == uuid.Nil {
		return false
	}
	permissions, err := permissionservice.GetUserPermissions(r.Context(), userID, workspaceID)
	if err != nil {
		return false
	}
	for _, permission := range permissions {
		if permission.ObjectID == uuid.Nil && permission.ObjectType == repository.WorkspaceObjectType && permission.Level == repository.PermissionLevelAdmin {
			return true
		}
		if permissionMatches(permission, objectType, level) {
			return true
		}
	}
	return false
}
