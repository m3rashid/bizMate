package agents

import (
	"encoding/json"
	"errors"
	"net/http"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	oauthdomain "bizMate/services/oauth"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func getExternalClients(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	allowedRows, err := queries.ListAllowedClients(r.Context(), workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	pendingRows, err := queries.ListPendingOAuthClients(r.Context(), workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	clients := contracts.ExternalClientsFromRows(allowedRows, pendingRows)
	clients.McpURL = utils.Env.McpBaseUrl
	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(clients, i18n.ToLocalStringCtx(r.Context(), "External clients fetched successfully")),
	)
	return nil
}

func allowClient(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())

	var req contracts.AllowClientRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	clientID, err := utils.StringToUuid(req.ClientID)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid client ID"))
	}
	if err := oauthdomain.ValidateScopes(req.MaxScopes, oauthdomain.KnownScopes); err != nil || len(req.MaxScopes) == 0 {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid scopes"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	client, err := queries.GetOAuthClient(r.Context(), clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Client not found"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if client.WorkspaceID.Valid && uuid.UUID(client.WorkspaceID.Bytes) != workspaceId {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Client not found"))
	}

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	// a lowered maximum must not leave tokens issued under the wider scopes alive: tokens carry their own scope copy
	previous, err := txQueries.GetAllowedClient(r.Context(), repository.GetAllowedClientParams{WorkspaceID: workspaceId, ClientID: clientID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return utils.NewError(http.StatusInternalServerError)
	}
	narrowed := err == nil && narrowsScopes(oauthdomain.UnmarshalStrings(previous.MaxScopes), req.MaxScopes)

	if client.Status != "approved" {
		if _, err := txQueries.UpdateOAuthClientStatus(r.Context(), repository.UpdateOAuthClientStatusParams{ID: clientID, Status: "approved"}); err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
	}
	if _, err := txQueries.UpsertAllowedClient(r.Context(), repository.UpsertAllowedClientParams{
		WorkspaceID:     workspaceId,
		ClientID:        clientID,
		MaxScopes:       marshalScopes(req.MaxScopes),
		RequireApproval: req.RequireApproval,
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if narrowed {
		connections, err := txQueries.ListAgentConnectionsForWorkspace(r.Context(), workspaceId)
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		for _, connection := range connections {
			if connection.ClientID != clientID || connection.Status != "active" {
				continue
			}
			if err := txQueries.RevokeConnectionTokens(r.Context(), connection.ID); err != nil {
				return utils.NewError(http.StatusInternalServerError)
			}
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(repository.AgentEventPolicyUpdated, utils.UserEmailFromContext(r.Context()), workspaceId, repository.AgentObjectType, repository.LogData{
		"client_id": clientID.String(),
	})

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.AllowedExternalClient{
		ClientID: clientID, ClientName: client.Name, MaxScopes: req.MaxScopes, RequireApproval: req.RequireApproval, Status: "approved",
	}, i18n.ToLocalStringCtx(r.Context(), "External client allowed")))
	return nil
}

func removeAllowedClient(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())

	var req contracts.ClientOnlyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	clientID, err := utils.StringToUuid(req.ClientID)
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid client ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if err := queries.DeleteAllowedClient(r.Context(), repository.DeleteAllowedClientParams{WorkspaceID: workspaceId, ClientID: clientID}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	// removing the client forces re-consent: kill its live connections now
	connections, err := queries.ListAgentConnectionsForWorkspace(r.Context(), workspaceId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	for _, connection := range connections {
		if connection.ClientID != clientID || connection.Status != "active" {
			continue
		}
		_, _ = queries.RevokeAgentConnection(r.Context(), connection.ID)
		_ = queries.RevokeConnectionTokens(r.Context(), connection.ID)
		_, _ = queries.UpdateAgentStatus(r.Context(), repository.UpdateAgentStatusParams{
			ID: connection.AgentID, WorkspaceID: workspaceId, Status: "archived",
		})
	}

	go utils.LogInfo(repository.AgentEventPolicyUpdated, utils.UserEmailFromContext(r.Context()), workspaceId, repository.AgentObjectType, repository.LogData{
		"client_id": clientID.String(),
	})

	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "External client removed")))
	return nil
}

// narrowsScopes reports whether next drops a scope that previous allowed.
func narrowsScopes(previous, next []string) bool {
	nextSet := map[string]bool{}
	for _, scope := range next {
		nextSet[scope] = true
	}
	for _, scope := range previous {
		if !nextSet[scope] {
			return true
		}
	}
	return false
}

func approvePendingClient(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())

	clientID, err := utils.StringToUuid(r.PathValue("clientId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid client ID"))
	}
	var req contracts.ApprovePendingClientRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	if len(req.MaxScopes) == 0 {
		req.MaxScopes = []string{oauthdomain.ScopeRead}
	}
	if err := oauthdomain.ValidateScopes(req.MaxScopes, oauthdomain.KnownScopes); err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid scopes"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	client, err := queries.GetOAuthClient(r.Context(), clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Client not found"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if client.WorkspaceID.Valid && uuid.UUID(client.WorkspaceID.Bytes) != workspaceId {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Client not found"))
	}

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	if _, err := txQueries.UpdateOAuthClientStatus(r.Context(), repository.UpdateOAuthClientStatusParams{ID: clientID, Status: "approved"}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Client not found"))
		}
		return utils.NewError(http.StatusInternalServerError)
	}
	if _, err := txQueries.UpsertAllowedClient(r.Context(), repository.UpsertAllowedClientParams{
		WorkspaceID:     workspaceId,
		ClientID:        clientID,
		MaxScopes:       marshalScopes(req.MaxScopes),
		RequireApproval: req.RequireApproval,
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "External client approved")))
	return nil
}

func rejectPendingClient(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	clientID, err := utils.StringToUuid(r.PathValue("clientId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid client ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	client, err := queries.GetOAuthClient(r.Context(), clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Client not found"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if client.WorkspaceID.Valid && uuid.UUID(client.WorkspaceID.Bytes) != workspaceId {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Client not found"))
	}
	if _, err := queries.UpdateOAuthClientStatus(r.Context(), repository.UpdateOAuthClientStatusParams{ID: clientID, Status: "rejected"}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	utils.SendJSON(w, http.StatusOK, utils.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "External client rejected")))
	return nil
}
