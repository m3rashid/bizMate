package mcp

import (
	"context"
	"errors"
	"strings"
	"time"

	"bizMate/agents"
	"bizMate/repository"
	"bizMate/services/oauth"
	"bizMate/services/permissions"
	"bizMate/utils"

	"github.com/jackc/pgx/v5"
)

var ErrUnauthorized = errors.New("unauthorized")

// ResolveBearer turns an Authorization header into a session: token row,
// connection, agent and workspace membership must all agree.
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
	if row.Resource != "" && row.Resource != utils.Env.McpBaseUrl {
		return Session{}, ErrUnauthorized
	}

	connection, err := queries.GetAgentConnection(ctx, row.ConnectionID)
	if err != nil || connection.Status != "active" {
		return Session{}, ErrUnauthorized
	}

	member, err := queries.IsUserWorkspaceMember(ctx, repository.IsUserWorkspaceMemberParams{
		UserID:      connection.UserID,
		WorkspaceID: connection.WorkspaceID,
	})
	if err != nil || !member {
		return Session{}, ErrUnauthorized
	}

	agentRow, err := queries.GetAgentById(ctx, connection.AgentID)
	if err != nil || agentRow.OwnerID != connection.UserID || agentRow.Status != "active" {
		return Session{}, ErrUnauthorized
	}

	scopes := oauth.UnmarshalScopes(connection.Scopes)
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
