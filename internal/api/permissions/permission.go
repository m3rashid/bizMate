package permissions

import (
	"net/http"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/shared"
	permissionservice "bizMate/internal/services/permissions"

	"github.com/google/uuid"
)

func getUserBarePermissionsOnly(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	userId := r.PathValue("userId")
	if userId == "" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User ID is required"))
	}

	userIdUuidV7, err := shared.StringToUuid(userId)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid User ID"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	barePermissions, err := queries.GetUserBarePermissions(
		r.Context(),
		repository.GetUserBarePermissionsParams{
			UserID:      userIdUuidV7,
			WorkspaceID: workspaceId,
		},
	)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.BarePermissionsFromModels(barePermissions), i18n.ToLocalStringCtx(r.Context(), "Bare permissions fetched successfully")))
	return nil
}

func getUserPermissions(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	permissions, err := permissionservice.GetUserPermissions(r.Context(), httpx.QueriesFromContext(r.Context()), userId, workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(contracts.RolePermissionsFromModels(permissions), i18n.ToLocalStringCtx(r.Context(), "Permissions fetched successfully")))
	return nil
}
