package oauth

import (
	"context"
	"errors"

	"bizMate/internal/data/repository"
	permissionservice "bizMate/internal/services/permissions"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Consent denials that callers turn into their own OAuth error responses.
var (
	ErrExternalClosed = errors.New("external connections are disabled in this workspace")
	ErrNoAgentAccess  = errors.New("user has no agent access in this workspace")
)

// ResolveClientPolicy applies the workspace's external policy to the client and returns its allowed scopes.
func (s Service) ResolveClientPolicy(ctx context.Context, workspaceID, clientID uuid.UUID) (externalPolicy string, maxScopes []string, err error) {
	externalPolicy = "allowlist"
	if policy, err := s.Queries.GetWorkspaceAgentPolicy(ctx, workspaceID); err == nil {
		externalPolicy = policy.ExternalPolicy
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", nil, err
	}
	if externalPolicy == "closed" {
		return externalPolicy, nil, ErrExternalClosed
	}

	maxScopes = KnownScopes
	allowed, err := s.Queries.GetAllowedClient(ctx, repository.GetAllowedClientParams{WorkspaceID: workspaceID, ClientID: clientID})
	if errors.Is(err, pgx.ErrNoRows) {
		if externalPolicy != "open" {
			return externalPolicy, nil, ErrClientNotAllowed
		}
	} else if err != nil {
		return "", nil, err
	} else {
		maxScopes = UnmarshalStrings(allowed.MaxScopes)
	}
	return externalPolicy, maxScopes, nil
}

// GrantScopes keeps the scopes the user can exercise, capped by their workspace permissions.
func (s Service) GrantScopes(ctx context.Context, userID, workspaceID uuid.UUID, scopes []string) ([]string, error) {
	userPermissions, err := permissionservice.GetUserPermissions(ctx, s.Queries, userID, workspaceID)
	if err != nil {
		return nil, err
	}
	if !CanUseAgents(userPermissions) {
		return nil, ErrNoAgentAccess
	}
	return CapScopesToUser(scopes, userPermissions), nil
}

func CapScopesToUser(scopes []string, permissions repository.RolePermissions) []string {
	out := []string{}
	for _, scope := range scopes {
		if scope == ScopeOffline {
			out = append(out, scope)
			continue
		}
		level := repository.PermissionLevelRead
		switch scope {
		case ScopeDraft:
			level = repository.PermissionLevelCreate
		case ScopeAct:
			level = repository.PermissionLevelUpdate
		}
		if userCanAny(permissions, level) {
			out = append(out, scope)
		}
	}
	return out
}

func userCanAny(permissions repository.RolePermissions, level repository.PermissionLevel) bool {
	for _, permission := range permissions {
		if permission.ObjectID != uuid.Nil {
			continue
		}
		if permission.ObjectType == repository.WorkspaceObjectType && permission.Level&repository.PermissionLevelAdmin != 0 {
			return true
		}
		// scopes are verbs, not object types: any object type holding the level is enough here;
		// the object-level check happens later in CanActor.
		if permission.Level&level != 0 {
			return true
		}
	}
	return false
}

func CanUseAgents(permissions repository.RolePermissions) bool {
	return permissionservice.Allows(permissions, repository.AgentObjectType, repository.PermissionLevelRead)
}

func IntersectScopes(requested, allowed []string) []string {
	allowedSet := map[string]bool{}
	for _, scope := range allowed {
		allowedSet[scope] = true
	}
	out := []string{}
	for _, scope := range requested {
		if allowedSet[scope] {
			out = append(out, scope)
		}
	}
	return out
}
