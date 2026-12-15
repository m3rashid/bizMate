package permissions

import (
	"context"
	"encoding/json"
	"errors"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Actor is whoever is asking: a user, or an agent acting for a user.
// ClientID is set when the request comes through an external MCP connection.
type Actor struct {
	UserID      uuid.UUID
	WorkspaceID uuid.UUID
	AgentID     *uuid.UUID
	ClientID    *uuid.UUID
}

// Reason explains a decision. It is returned to the caller so the API can
// localize the message and the audit log can record why something was denied.
type Reason string

const (
	ReasonAllowed             Reason = "allowed"
	ReasonNotMember           Reason = "not_member"
	ReasonNotOwner            Reason = "not_owner"
	ReasonAgentInactive       Reason = "agent_inactive"
	ReasonWorkspaceDisabled   Reason = "workspace_disabled"
	ReasonWorkspaceCap        Reason = "workspace_cap"
	ReasonOutOfScope          Reason = "out_of_scope"
	ReasonOwnerLostPermission Reason = "owner_lost_permission"
	ReasonClientNotAllowed    Reason = "client_not_allowed"
)

// AgentAccess is the part of an agent the permission check needs.
type AgentAccess struct {
	OwnerID uuid.UUID
	Status  string
	Scopes  []repository.AgentScope
}

// PolicyAccess is the workspace envelope every agent action is checked against.
type PolicyAccess struct {
	Enabled              bool
	ForbiddenObjectTypes []string
}

// Evaluate is the pure decision function: an agent may do something only if it
// is active, the workspace allows agents for that object type, the agent was
// granted the scope, and the owner still holds the same permission. The agent
// scope is never widened by the owner's permissions, and the owner's loss of a
// permission immediately narrows the agent.
func Evaluate(agent AgentAccess, policy PolicyAccess, ownerPermissions repository.RolePermissions, objectType repository.ObjectType, level repository.PermissionLevel) Reason {
	if agent.Status != "active" {
		return ReasonAgentInactive
	}
	if !policy.Enabled {
		return ReasonWorkspaceDisabled
	}
	for _, forbidden := range policy.ForbiddenObjectTypes {
		if forbidden == string(objectType) {
			return ReasonWorkspaceCap
		}
	}
	if !scopeAllows(agent.Scopes, objectType, level) {
		return ReasonOutOfScope
	}
	if !userAllows(ownerPermissions, objectType, level) {
		return ReasonOwnerLostPermission
	}
	return ReasonAllowed
}

func scopeAllows(scopes []repository.AgentScope, objectType repository.ObjectType, level repository.PermissionLevel) bool {
	for _, scope := range scopes {
		if scope.ObjectType == string(objectType) && scope.Level&int32(level) != 0 {
			return true
		}
	}
	return false
}

// userAllows mirrors the HTTP permission middleware: workspace-scoped grants
// only (object_id null), and a workspace admin grant passes every check.
func userAllows(permissions repository.RolePermissions, objectType repository.ObjectType, level repository.PermissionLevel) bool {
	for _, permission := range permissions {
		if permission.ObjectID != uuid.Nil {
			continue
		}
		if permission.ObjectType == repository.WorkspaceObjectType && permission.Level == repository.PermissionLevelAdmin {
			return true
		}
		if permission.ObjectType == objectType && permission.Level&level != 0 {
			return true
		}
	}
	return false
}

// CanActor loads the data Evaluate needs and applies the check. It is used by
// the HTTP layer, the agent executor and the MCP pipeline, so it must stay
// fiber-free. objectID is accepted for future object-scoped grants; grants are
// workspace-scoped today, matching the HTTP middleware.
func CanActor(ctx context.Context, actor Actor, objectType repository.ObjectType, objectID uuid.UUID, level repository.PermissionLevel) (Reason, error) {
	if actor.UserID == uuid.Nil || actor.WorkspaceID == uuid.Nil {
		return ReasonNotMember, nil
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return "", err
	}
	queries := repository.New(pgConn)

	member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
		UserID:      actor.UserID,
		WorkspaceID: actor.WorkspaceID,
	})
	if err != nil {
		return "", err
	}
	if !member {
		return ReasonNotMember, nil
	}

	// Management endpoints check the user's own RBAC; only agent actions go
	// through the agent intersection.
	if actor.AgentID == nil {
		userPermissions, err := GetUserPermissionsUncached(ctx, actor.UserID, actor.WorkspaceID)
		if err != nil {
			return "", err
		}
		if userAllows(userPermissions, objectType, level) {
			return ReasonAllowed, nil
		}
		return ReasonNotOwner, nil
	}

	// External callers must have a live connection for this client, user and
	// workspace, pointing at the same agent. Scope tiers are checked by MCP.
	if actor.ClientID != nil {
		connection, err := queries.GetActiveConnection(ctx, repository.GetActiveConnectionParams{
			ClientID:    *actor.ClientID,
			UserID:      actor.UserID,
			WorkspaceID: actor.WorkspaceID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ReasonClientNotAllowed, nil
		}
		if err != nil {
			return "", err
		}
		if connection.AgentID != *actor.AgentID {
			return ReasonClientNotAllowed, nil
		}
		// removing a client from the allowlist must take effect on the next call
		if _, err := queries.GetAllowedClient(ctx, repository.GetAllowedClientParams{
			WorkspaceID: actor.WorkspaceID,
			ClientID:    *actor.ClientID,
		}); errors.Is(err, pgx.ErrNoRows) {
			return ReasonClientNotAllowed, nil
		} else if err != nil {
			return "", err
		}
	}

	agentRow, err := queries.GetAgentById(ctx, *actor.AgentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReasonNotOwner, nil
	}
	if err != nil {
		return "", err
	}
	if agentRow.OwnerID != actor.UserID || agentRow.WorkspaceID != actor.WorkspaceID {
		return ReasonNotOwner, nil
	}

	scopes, err := queries.ListAgentScopes(ctx, agentRow.ID)
	if err != nil {
		return "", err
	}

	policy := PolicyAccess{}
	policyRow, err := queries.GetWorkspaceAgentPolicy(ctx, actor.WorkspaceID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// no policy row means agents are not enabled: fail closed
	case err != nil:
		return "", err
	default:
		policy.Enabled = policyRow.Enabled
		_ = json.Unmarshal(policyRow.ForbiddenObjectTypes, &policy.ForbiddenObjectTypes)
	}

	ownerPermissions, err := GetUserPermissionsUncached(ctx, actor.UserID, actor.WorkspaceID)
	if err != nil {
		return "", err
	}

	return Evaluate(
		AgentAccess{OwnerID: agentRow.OwnerID, Status: agentRow.Status, Scopes: scopes},
		policy,
		ownerPermissions,
		objectType,
		level,
	), nil
}
