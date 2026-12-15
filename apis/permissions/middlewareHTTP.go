package permissions

import (
	"net/http"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
)

type CheckPermissionMiddlewareConfig struct {
	AllowWithoutWorkspace bool
	AllowWithoutUser      bool
}

// CheckPermission relies on the auth middleware having stored the identity in
// the request context.
func CheckPermission(
	objectType repository.ObjectType,
	permissionLevel repository.PermissionLevel,
	_config ...CheckPermissionMiddlewareConfig,
) func(http.Handler) http.Handler {
	config := CheckPermissionMiddlewareConfig{}
	if len(_config) > 0 {
		config = _config[0]
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, workspaceID := utils.UserAndWorkspaceIDsFromContext(r.Context())
			if userID == uuid.Nil {
				if config.AllowWithoutUser {
					next.ServeHTTP(w, r)
					return
				}
				utils.WriteError(w, r, utils.NewError(http.StatusUnauthorized))
				return
			}
			if workspaceID == uuid.Nil {
				if config.AllowWithoutWorkspace {
					next.ServeHTTP(w, r)
					return
				}
				utils.WriteError(w, r, utils.NewError(http.StatusUnauthorized))
				return
			}

			permissions, err := getUserPermissionsHelper(r.Context(), userID, workspaceID)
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

// HasPermissionRequest is the net/http twin of HasPermission, for handlers that
// check inside the body (e.g. export).
func HasPermissionRequest(r *http.Request, objectType repository.ObjectType, level repository.PermissionLevel) bool {
	userID, workspaceID := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userID == uuid.Nil || workspaceID == uuid.Nil {
		return false
	}
	permissions, err := getUserPermissionsHelper(r.Context(), userID, workspaceID)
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
