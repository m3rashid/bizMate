package authz

import (
	"net/http"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	permissionservice "bizMate/internal/services/permissions"

	"github.com/google/uuid"
)

// CheckPermission relies on the auth middleware having stored the identity in the request context.
func CheckPermission(
	objectType repository.ObjectType,
	permissionLevel repository.PermissionLevel,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, workspaceID := authn.UserAndWorkspaceIDsFromContext(r.Context())
			if userID == uuid.Nil || workspaceID == uuid.Nil {
				httpx.WriteError(w, r, httpx.NewError(http.StatusUnauthorized))
				return
			}

			permissions, err := permissionservice.GetUserPermissions(r.Context(), httpx.QueriesFromContext(r.Context()), userID, workspaceID)
			if err != nil {
				httpx.WriteError(w, r, httpx.NewError(http.StatusInternalServerError))
				return
			}

			if permissionservice.Allows(permissions, objectType, permissionLevel) {
				next.ServeHTTP(w, r)
				return
			}
			httpx.WriteError(w, r, httpx.NewError(http.StatusForbidden))
		})
	}
}

// HasPermissionRequest is the net/http twin of HasPermission, for handlers checking inside the body (e.g. export).
func HasPermissionRequest(r *http.Request, objectType repository.ObjectType, level repository.PermissionLevel) bool {
	userID, workspaceID := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userID == uuid.Nil || workspaceID == uuid.Nil {
		return false
	}
	permissions, err := permissionservice.GetUserPermissions(r.Context(), httpx.QueriesFromContext(r.Context()), userID, workspaceID)
	if err != nil {
		return false
	}
	return permissionservice.Allows(permissions, objectType, level)
}
