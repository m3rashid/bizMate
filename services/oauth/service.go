package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"bizMate/repository"
	"bizMate/services/notifications"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Service struct {
	Queries *repository.Queries
}

type Tokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token,omitempty"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	Scope        string `json:"scope"`
}

// RevokeConnectionsForUser kills a user's external agent connections, forcing
// re-consent after a credential change.
func RevokeConnectionsForUser(ctx context.Context, q *repository.Queries, userID uuid.UUID) {
	_ = q.RevokeUserConnectionTokens(ctx, userID)
	connections, err := q.RevokeUserConnections(ctx, userID)
	if err != nil {
		return
	}
	for _, connection := range connections {
		logConnectionRevoked(connection.WorkspaceID, connection.AgentID, connection.UserID, connection.ID, "credential_change")
	}
}

// logConnectionRevoked keeps bulk revocations (credential change, token theft,
// idle expiry, RFC 7009) in the same audit trail as the explicit endpoint.
func logConnectionRevoked(workspaceID, agentID, userID, connectionID uuid.UUID, cause string) {
	if workspaceID == uuid.Nil || connectionID == uuid.Nil {
		return
	}
	go utils.LogInfo(repository.AgentEventConnectionRevoked, "", workspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": agentID.String(), "owner_id": userID.String(), "connection_id": connectionID.String(), "cause": cause,
	})
}

func marshalJSON(value interface{}) []byte {
	raw, _ := json.Marshal(value)
	return raw
}

func UnmarshalScopes(raw []byte) []string {
	out := []string{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func UnmarshalStrings(raw []byte) []string {
	out := []string{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func (s Service) RegisterClient(ctx context.Context, name string, redirectURIs []string) (repository.OauthClient, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(redirectURIs) == 0 {
		return repository.OauthClient{}, ErrInvalidRequest
	}
	for _, uri := range redirectURIs {
		if !ValidRedirectURI(uri) {
			return repository.OauthClient{}, ErrInvalidRequest
		}
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return repository.OauthClient{}, err
	}
	return s.Queries.CreateOAuthClient(ctx, repository.CreateOAuthClientParams{
		ID:           id,
		Name:         name,
		RedirectUris: marshalJSON(redirectURIs),
		Status:       "pending",
	})
}

func (s Service) CreateCode(ctx context.Context, userID, workspaceID, clientID uuid.UUID, redirectURI string, scopes []string, challenge, resource string) (string, error) {
	code, err := NewSecret(CodePrefix)
	if err != nil {
		return "", err
	}
	_, err = s.Queries.CreateAuthorizationCode(ctx, repository.CreateAuthorizationCodeParams{
		CodeHash:      HashSecret(code),
		ClientID:      clientID,
		UserID:        userID,
		WorkspaceID:   workspaceID,
		Scopes:        marshalJSON(scopes),
		RedirectUri:   redirectURI,
		CodeChallenge: challenge,
		Resource:      resource,
		ExpiresAt:     pgtype.Timestamptz{Time: time.Now().Add(CodeTTL * time.Second), Valid: true},
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

// ExchangeCode turns a valid authorization code into a token pair, creating or
// updating the external agent connection for this client, user and workspace.
func (s Service) ExchangeCode(ctx context.Context, clientID uuid.UUID, code, redirectURI, verifier, resource string) (Tokens, error) {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return Tokens{}, err
	}
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return Tokens{}, err
	}
	defer tx.Rollback(ctx)
	q := s.Queries.WithTx(tx)

	row, err := q.GetAuthorizationCodeForUpdate(ctx, HashSecret(code))
	if errors.Is(err, pgx.ErrNoRows) {
		return Tokens{}, ErrInvalidGrant
	}
	if err != nil {
		return Tokens{}, err
	}
	if row.Used ||
		row.ClientID != clientID ||
		row.RedirectUri != redirectURI ||
		row.Resource != resource ||
		!row.ExpiresAt.Valid ||
		time.Now().After(row.ExpiresAt.Time) ||
		!VerifyPKCE(row.CodeChallenge, "S256", verifier) {
		return Tokens{}, ErrInvalidGrant
	}

	if err := q.MarkAuthorizationCodeUsed(ctx, HashSecret(code)); err != nil {
		return Tokens{}, err
	}

	scopes := UnmarshalScopes(row.Scopes)
	connection, err := ensureConnection(ctx, q, clientID, row.UserID, row.WorkspaceID, scopes)
	if err != nil {
		return Tokens{}, err
	}
	tokens, err := issueTokens(ctx, q, connection, uuid.New(), scopes, row.Resource)
	if err != nil {
		return Tokens{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Tokens{}, err
	}
	return tokens, nil
}

func ensureConnection(ctx context.Context, q *repository.Queries, clientID, userID, workspaceID uuid.UUID, scopes []string) (repository.AgentConnection, error) {
	existing, err := q.GetActiveConnection(ctx, repository.GetActiveConnectionParams{
		ClientID:    clientID,
		UserID:      userID,
		WorkspaceID: workspaceID,
	})
	if err == nil {
		updated, err := q.UpdateConnectionScopes(ctx, repository.UpdateConnectionScopesParams{ID: existing.ID, Scopes: marshalJSON(scopes)})
		if err != nil {
			return repository.AgentConnection{}, err
		}
		// a re-consent may narrow the scopes, and tokens carry their own scope
		// copy: revoke every old token so none outlives the consent it was
		// issued under. The exchange issues a fresh pair in the same tx.
		if err := q.RevokeConnectionTokens(ctx, existing.ID); err != nil {
			return repository.AgentConnection{}, err
		}
		// mirror the scopes on the agent
		if err := q.DeleteAgentScopes(ctx, existing.AgentID); err != nil {
			return repository.AgentConnection{}, err
		}
		for _, scope := range AgentScopesForOAuth(scopes) {
			if err := q.AddAgentScope(ctx, repository.AddAgentScopeParams{
				AgentID:    existing.AgentID,
				ObjectType: string(scope.ObjectType),
				Level:      int32(scope.Level),
			}); err != nil {
				return repository.AgentConnection{}, err
			}
		}
		return updated, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return repository.AgentConnection{}, err
	}

	client, err := q.GetOAuthClient(ctx, clientID)
	if err != nil {
		return repository.AgentConnection{}, err
	}

	agentID, err := utils.GenerateUuidV7()
	if err != nil {
		return repository.AgentConnection{}, err
	}
	if _, err := q.CreateAgent(ctx, repository.CreateAgentParams{
		ID:             agentID,
		WorkspaceID:    workspaceID,
		OwnerID:        userID,
		Kind:           "external",
		Name:           client.Name,
		Avatar:         "",
		ApprovalPolicy: "ask",
	}); err != nil {
		return repository.AgentConnection{}, err
	}
	for _, scope := range AgentScopesForOAuth(scopes) {
		if err := q.AddAgentScope(ctx, repository.AddAgentScopeParams{
			AgentID:    agentID,
			ObjectType: string(scope.ObjectType),
			Level:      int32(scope.Level),
		}); err != nil {
			return repository.AgentConnection{}, err
		}
	}

	connectionID, err := utils.GenerateUuidV7()
	if err != nil {
		return repository.AgentConnection{}, err
	}
	connection, err := q.CreateAgentConnection(ctx, repository.CreateAgentConnectionParams{
		ID:          connectionID,
		AgentID:     agentID,
		ClientID:    clientID,
		UserID:      userID,
		WorkspaceID: workspaceID,
		Scopes:      marshalJSON(scopes),
	})
	if err != nil {
		return repository.AgentConnection{}, err
	}

	// a client flagged require_approval waits for an admin before use
	if allowed, allowErr := q.GetAllowedClient(ctx, repository.GetAllowedClientParams{WorkspaceID: workspaceID, ClientID: clientID}); allowErr == nil && allowed.RequireApproval {
		connection, err = q.SetAgentConnectionStatus(ctx, repository.SetAgentConnectionStatusParams{ID: connection.ID, Status: "suspended"})
		if err != nil {
			return repository.AgentConnection{}, err
		}
	}

	go utils.LogInfo(repository.AgentEventConnectionCreated, "", workspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": agentID.String(), "owner_id": userID.String(), "client_id": clientID.String(),
	})
	notifications.NotifyAgentUser(ctx, q, workspaceID, userID, "External agent connected",
		"An external agent was connected to your account.", "/app/"+workspaceID.String()+"/connections", agentID)
	if workspace, err := q.GetWorkspaceById(ctx, workspaceID); err == nil && workspace.CreatedByID != userID {
		notifications.NotifyAgentUser(ctx, q, workspaceID, workspace.CreatedByID, "New external agent connection",
			"A member connected an external agent to this workspace.", "/app/"+workspaceID.String()+"/connections", agentID)
	}

	// anomaly signal: a burst of connections from one member
	if recent, err := q.CountRecentConnectionsForUser(ctx, repository.CountRecentConnectionsForUserParams{
		UserID:      userID,
		WorkspaceID: workspaceID,
		CreatedAt:   pgtype.Timestamptz{Time: time.Now().Add(-24 * time.Hour), Valid: true},
	}); err == nil && recent > 3 {
		if workspace, err := q.GetWorkspaceById(ctx, workspaceID); err == nil {
			notifications.NotifyAgentUser(ctx, q, workspaceID, workspace.CreatedByID, "Unusual external agent activity",
				"A member connected more than 3 external agents in 24 hours.", "/app/"+workspaceID.String()+"/connections", agentID)
		}
	}
	return connection, nil
}

func issueTokens(ctx context.Context, q *repository.Queries, connection repository.AgentConnection, familyID uuid.UUID, scopes []string, resource string) (Tokens, error) {
	access, err := NewSecret(AccessPrefix)
	if err != nil {
		return Tokens{}, err
	}
	refresh, err := NewSecret(RefreshPrefix)
	if err != nil {
		return Tokens{}, err
	}

	accessID, err := utils.GenerateUuidV7()
	if err != nil {
		return Tokens{}, err
	}
	if _, err := q.CreateOAuthToken(ctx, repository.CreateOAuthTokenParams{
		ID:           accessID,
		ClientID:     connection.ClientID,
		ConnectionID: connection.ID,
		UserID:       connection.UserID,
		WorkspaceID:  connection.WorkspaceID,
		Kind:         "access",
		TokenHash:    HashSecret(access),
		FamilyID:     familyID,
		Scopes:       marshalJSON(scopes),
		ExpiresAt:    pgtype.Timestamptz{Time: time.Now().Add(AccessTokenTTL * time.Second), Valid: true},
		Resource:     resource,
	}); err != nil {
		return Tokens{}, err
	}

	refreshID, err := utils.GenerateUuidV7()
	if err != nil {
		return Tokens{}, err
	}
	if _, err := q.CreateOAuthToken(ctx, repository.CreateOAuthTokenParams{
		ID:           refreshID,
		ClientID:     connection.ClientID,
		ConnectionID: connection.ID,
		UserID:       connection.UserID,
		WorkspaceID:  connection.WorkspaceID,
		Kind:         "refresh",
		TokenHash:    HashSecret(refresh),
		FamilyID:     familyID,
		Scopes:       marshalJSON(scopes),
		ExpiresAt:    pgtype.Timestamptz{Time: time.Now().Add(RefreshTokenTTL * time.Second), Valid: true},
		Resource:     resource,
	}); err != nil {
		return Tokens{}, err
	}

	return Tokens{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    AccessTokenTTL,
		Scope:        JoinScopes(scopes),
	}, nil
}

// Refresh rotates the pair. Presenting an already-rotated refresh token is
// treated as theft: the whole family and the connection are revoked.
func (s Service) Refresh(ctx context.Context, clientID uuid.UUID, refreshToken string) (Tokens, error) {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return Tokens{}, err
	}
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return Tokens{}, err
	}
	defer tx.Rollback(ctx)
	q := s.Queries.WithTx(tx)

	row, err := q.GetOAuthTokenByHashForUpdate(ctx, HashSecret(refreshToken))
	if errors.Is(err, pgx.ErrNoRows) {
		return Tokens{}, ErrInvalidGrant
	}
	if err != nil {
		return Tokens{}, err
	}
	if row.Kind != "refresh" || row.ClientID != clientID {
		return Tokens{}, ErrInvalidGrant
	}
	if row.RevokedAt.Valid {
		// reuse means theft only when the family is still live: a token revoked
		// on purpose (re-consent, policy change, client removal) must just fail,
		// not take the whole connection down with it
		active, _ := q.CountActiveTokensInFamily(ctx, row.FamilyID)
		if active > 0 {
			connection, _ := q.GetAgentConnection(ctx, row.ConnectionID)
			_ = q.RevokeTokenFamily(ctx, row.FamilyID)
			_, _ = q.RevokeAgentConnection(ctx, row.ConnectionID)
			_ = tx.Commit(ctx)
			logConnectionRevoked(connection.WorkspaceID, connection.AgentID, connection.UserID, connection.ID, "refresh_reuse")
		}
		return Tokens{}, ErrInvalidGrant
	}
	if !row.ExpiresAt.Valid || time.Now().After(row.ExpiresAt.Time) {
		return Tokens{}, ErrInvalidGrant
	}

	connection, err := q.GetAgentConnection(ctx, row.ConnectionID)
	if err != nil || connection.Status != "active" {
		return Tokens{}, ErrInvalidGrant
	}
	// idle means no use of the connection at all: MCP calls touch the
	// connection, so a busy connection must never expire under the user
	lastUsed := row.LastUsedAt
	if connection.LastUsedAt.Valid {
		lastUsed = connection.LastUsedAt
	}
	if lastUsed.Valid && time.Since(lastUsed.Time) > RefreshTokenTTL*time.Second {
		_ = q.RevokeTokenFamily(ctx, row.FamilyID)
		_, _ = q.RevokeAgentConnection(ctx, row.ConnectionID)
		_ = tx.Commit(ctx)
		logConnectionRevoked(connection.WorkspaceID, connection.AgentID, connection.UserID, connection.ID, "idle_expiry")
		return Tokens{}, ErrInvalidGrant
	}

	_ = q.TouchOAuthToken(ctx, row.ID)
	if err := q.RevokeOAuthToken(ctx, row.ID); err != nil {
		return Tokens{}, err
	}
	tokens, err := issueTokens(ctx, q, connection, row.FamilyID, UnmarshalScopes(row.Scopes), row.Resource)
	if err != nil {
		return Tokens{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Tokens{}, err
	}
	return tokens, nil
}

// Revoke is idempotent and never reveals whether the token existed.
func (s Service) Revoke(ctx context.Context, clientID uuid.UUID, token string) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return err
	}
	tx, err := pgConn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.Queries.WithTx(tx)

	row, err := q.GetOAuthTokenByHashForUpdate(ctx, HashSecret(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if row.ClientID != clientID {
		return nil
	}

	// revoking either token kills the whole grant: access and refresh tokens
	// of a connection always die together (PRD 8.3)
	_ = q.RevokeOAuthToken(ctx, row.ID)
	connection, _ := q.GetAgentConnection(ctx, row.ConnectionID)
	_ = q.RevokeTokenFamily(ctx, row.FamilyID)
	_, _ = q.RevokeAgentConnection(ctx, row.ConnectionID)
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	logConnectionRevoked(connection.WorkspaceID, connection.AgentID, connection.UserID, connection.ID, "client_revoke")
	return nil
}
