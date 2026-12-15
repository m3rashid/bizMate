package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"bizMate/apis/permissions"
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/services/notifications"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func marshalScopes(scopes []string) []byte {
	raw, _ := json.Marshal(scopes)
	return raw
}

func listConnections(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	views := []contracts.AgentConnection{}
	if permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		rows, err := queries.ListAgentConnectionsForWorkspaceWithClient(r.Context(), workspaceId)
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		for _, row := range rows {
			views = append(views, contracts.AgentConnectionFromModel(repository.AgentConnection{
				ID: row.ID, AgentID: row.AgentID, ClientID: row.ClientID, UserID: row.UserID,
				WorkspaceID: row.WorkspaceID, Scopes: row.Scopes, Status: row.Status,
				ToolCallCount: row.ToolCallCount, CreatedAt: row.CreatedAt,
				LastUsedAt: row.LastUsedAt, RevokedAt: row.RevokedAt,
			}, row.ClientName))
		}
	} else {
		rows, err := queries.ListAgentConnectionsForUserWithClient(r.Context(), repository.ListAgentConnectionsForUserWithClientParams{
			UserID:      userId,
			WorkspaceID: workspaceId,
		})
		if err != nil {
			return utils.NewError(http.StatusInternalServerError)
		}
		for _, row := range rows {
			views = append(views, contracts.AgentConnectionFromModel(repository.AgentConnection{
				ID: row.ID, AgentID: row.AgentID, ClientID: row.ClientID, UserID: row.UserID,
				WorkspaceID: row.WorkspaceID, Scopes: row.Scopes, Status: row.Status,
				ToolCallCount: row.ToolCallCount, CreatedAt: row.CreatedAt,
				LastUsedAt: row.LastUsedAt, RevokedAt: row.RevokedAt,
			}, row.ClientName))
		}
	}

	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(views, i18n.ToLocalStringCtx(r.Context(), "Connections fetched successfully")),
	)
	return nil
}

func approveConnection(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	connectionId, err := utils.StringToUuid(r.PathValue("connectionId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid connection ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	connection, err := queries.GetAgentConnection(r.Context(), connectionId)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && connection.WorkspaceID != workspaceId) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Connection not found"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if connection.Status != "suspended" {
		return utils.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "This connection is not waiting for approval"))
	}

	approved, err := queries.SetAgentConnectionStatus(r.Context(), repository.SetAgentConnectionStatusParams{ID: connection.ID, Status: "active"})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	notifications.NotifyAgentUser(r.Context(), queries, workspaceId, connection.UserID, "External agent approved",
		"An external agent connection was approved.", fmt.Sprintf("/app/%s/connections", workspaceId), connection.AgentID)

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.AgentConnectionFromModel(approved, ""), i18n.ToLocalStringCtx(r.Context(), "Connection approved")))
	return nil
}

func revokeConnection(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	connectionId, err := utils.StringToUuid(r.PathValue("connectionId"))
	if err != nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid connection ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	connection, err := queries.GetAgentConnection(r.Context(), connectionId)
	if errors.Is(err, pgx.ErrNoRows) {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Connection not found"))
	}
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if connection.WorkspaceID != workspaceId {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Connection not found"))
	}
	if connection.UserID != userId && !permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return utils.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot revoke this connection"))
	}
	if connection.Status == "revoked" {
		utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.AgentConnectionFromModel(connection, ""), i18n.ToLocalStringCtx(r.Context(), "Connection already revoked")))
		return nil
	}

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	revoked, err := txQueries.RevokeAgentConnection(r.Context(), connectionId)
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := txQueries.RevokeConnectionTokens(r.Context(), connectionId); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if _, err := txQueries.UpdateAgentStatus(r.Context(), repository.UpdateAgentStatusParams{
		ID:          connection.AgentID,
		WorkspaceID: workspaceId,
		Status:      "archived",
	}); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := txQueries.CancelPendingApprovalsForAgent(r.Context(), connection.AgentID); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}

	go utils.LogInfo(repository.AgentEventConnectionRevoked, utils.UserEmailFromContext(r.Context()), workspaceId, repository.AgentObjectType, repository.LogData{
		"agent_id":  connection.AgentID.String(),
		"owner_id":  connection.UserID.String(),
		"client_id": connection.ClientID.String(),
	})
	notifications.NotifyAgentUser(r.Context(), queries, workspaceId, connection.UserID, "Connection revoked",
		"An external agent connection was revoked.", fmt.Sprintf("/app/%s/connections", workspaceId), connection.AgentID)

	utils.SendJSON(w, http.StatusOK, utils.SendResponse(contracts.AgentConnectionFromModel(revoked, ""), i18n.ToLocalStringCtx(r.Context(), "Connection revoked")))
	return nil
}
