package mcp

import (
	"context"
	"errors"
	"strings"
	"time"

	"bizMate/internal/data/repository"
	"bizMate/internal/domain/agents"
	"bizMate/internal/platform/env"
	"bizMate/internal/services/oauth"
	"bizMate/internal/services/permissions"

	"github.com/jackc/pgx/v5"
)

var ErrUnauthorized = errors.New("unauthorized")

// ResolveBearer turns the Authorization header into a session: token, connection, agent and membership must agree.
func ResolveBearer(ctx context.Context, queries *repository.Queries, header string) (Session, error) {
	if !strings.HasPrefix(header, "Bearer ") {
		return Session{}, ErrUnauthorized
	}
	secret := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	if secret == "" {
		return Session{}, ErrUnauthorized
	}

	row, err := queries.GetOAuthTokenByHash(ctx, oauth.HashSecret(secret))
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrUnauthorized
	}
	if err != nil {
		return Session{}, err
	}
	if row.Kind != "access" || row.RevokedAt.Valid || !row.ExpiresAt.Valid || time.Now().After(row.ExpiresAt.Time) {
		return Session{}, ErrUnauthorized
	}
	if row.Resource != env.Env.McpBaseUrl {
		return Session{}, ErrUnauthorized
	}

	connection, err := queries.GetAgentConnection(ctx, row.ConnectionID)
	if err != nil || connection.Status != "active" {
		return Session{}, ErrUnauthorized
	}
	// the token names its own user, workspace and client: it must never outlive or drift from the connection it was issued for
	if connection.UserID != row.UserID || connection.WorkspaceID != row.WorkspaceID || connection.ClientID != row.ClientID {
		return Session{}, ErrUnauthorized
	}

	member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
		UserID:      connection.UserID,
		WorkspaceID: connection.WorkspaceID,
	})
	if err != nil || !member {
		return Session{}, ErrUnauthorized
	}

	// the workspace policy is checked on every call, not only at consent: disabling agents must cut live connections now
	if policy, err := queries.GetWorkspaceAgentPolicy(ctx, connection.WorkspaceID); err == nil {
		if !policy.Enabled || policy.ExternalPolicy == "closed" {
			return Session{}, ErrUnauthorized
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Session{}, err
	}

	agentRow, err := queries.GetAgentById(ctx, connection.AgentID)
	if err != nil || agentRow.OwnerID != connection.UserID || agentRow.Status != "active" {
		return Session{}, ErrUnauthorized
	}

	// authority comes from the token, not the connection row: re-consent must not widen tokens issued under narrower scopes
	scopes := oauth.UnmarshalStrings(row.Scopes)
	agentID := connection.AgentID
	clientID := connection.ClientID
	_ = queries.TouchOAuthToken(ctx, row.ID)

	return Session{
		Actor: permissions.Actor{
			UserID:      connection.UserID,
			WorkspaceID: connection.WorkspaceID,
			AgentID:     &agentID,
			ClientID:    &clientID,
		},
		Scopes:       scopes,
		Tier:         agents.MCPTier(oauth.MCPTierForScopes(scopes)),
		ConnectionID: connection.ID,
	}, nil
}
