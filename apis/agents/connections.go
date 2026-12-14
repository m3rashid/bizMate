package agents

import (
	"encoding/json"
	"errors"
	"fmt"

	"bizMate/apis/permissions"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/services/notifications"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type connectionView struct {
	ID            uuid.UUID          `json:"id"`
	AgentID       uuid.UUID          `json:"agent_id"`
	ClientID      uuid.UUID          `json:"client_id"`
	ClientName    string             `json:"client_name"`
	UserID        uuid.UUID          `json:"user_id"`
	Status        string             `json:"status"`
	Scopes        []string           `json:"scopes"`
	ToolCallCount int64              `json:"tool_call_count"`
	CreatedAt     pgtype.Timestamptz `json:"created_at"`
	LastUsedAt    pgtype.Timestamptz `json:"last_used_at"`
	RevokedAt     pgtype.Timestamptz `json:"revoked_at"`
}

func unmarshalScopes(raw []byte) []string {
	out := []string{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func marshalScopes(scopes []string) []byte {
	raw, _ := json.Marshal(scopes)
	return raw
}

func toConnectionView(connection repository.AgentConnection, clientName string) connectionView {
	return connectionView{
		ID:            connection.ID,
		AgentID:       connection.AgentID,
		ClientID:      connection.ClientID,
		ClientName:    clientName,
		UserID:        connection.UserID,
		Status:        connection.Status,
		Scopes:        unmarshalScopes(connection.Scopes),
		ToolCallCount: connection.ToolCallCount,
		CreatedAt:     connection.CreatedAt,
		LastUsedAt:    connection.LastUsedAt,
		RevokedAt:     connection.RevokedAt,
	}
}

func listConnections(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	views := []connectionView{}
	if permissions.HasPermission(ctx, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		rows, err := queries.ListAgentConnectionsForWorkspaceWithClient(ctx.Context(), workspaceId)
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		for _, row := range rows {
			views = append(views, toConnectionView(repository.AgentConnection{
				ID: row.ID, AgentID: row.AgentID, ClientID: row.ClientID, UserID: row.UserID,
				WorkspaceID: row.WorkspaceID, Scopes: row.Scopes, Status: row.Status,
				ToolCallCount: row.ToolCallCount, CreatedAt: row.CreatedAt,
				LastUsedAt: row.LastUsedAt, RevokedAt: row.RevokedAt,
			}, row.ClientName))
		}
	} else {
		rows, err := queries.ListAgentConnectionsForUserWithClient(ctx.Context(), repository.ListAgentConnectionsForUserWithClientParams{
			UserID:      userId,
			WorkspaceID: workspaceId,
		})
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		for _, row := range rows {
			views = append(views, toConnectionView(repository.AgentConnection{
				ID: row.ID, AgentID: row.AgentID, ClientID: row.ClientID, UserID: row.UserID,
				WorkspaceID: row.WorkspaceID, Scopes: row.Scopes, Status: row.Status,
				ToolCallCount: row.ToolCallCount, CreatedAt: row.CreatedAt,
				LastUsedAt: row.LastUsedAt, RevokedAt: row.RevokedAt,
			}, row.ClientName))
		}
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(views, i18n.ToLocalString(ctx, "Connections fetched successfully")),
	)
}

func approveConnection(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	connectionId, err := utils.StringToUuid(ctx.Params("connectionId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid connection ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	connection, err := queries.GetAgentConnection(ctx.Context(), connectionId)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && connection.WorkspaceID != workspaceId) {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Connection not found"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if connection.Status != "suspended" {
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "This connection is not waiting for approval"))
	}

	approved, err := queries.SetAgentConnectionStatus(ctx.Context(), repository.SetAgentConnectionStatusParams{ID: connection.ID, Status: "active"})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	notifications.NotifyAgentUser(ctx.Context(), queries, workspaceId, connection.UserID, "External agent approved",
		"An external agent connection was approved.", fmt.Sprintf("/app/%s/connections", workspaceId), connection.AgentID)

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(toConnectionView(approved, ""), i18n.ToLocalString(ctx, "Connection approved")))
}

func revokeConnection(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	connectionId, err := utils.StringToUuid(ctx.Params("connectionId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid connection ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	connection, err := queries.GetAgentConnection(ctx.Context(), connectionId)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Connection not found"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if connection.WorkspaceID != workspaceId {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Connection not found"))
	}
	if connection.UserID != userId && !permissions.HasPermission(ctx, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You cannot revoke this connection"))
	}
	if connection.Status == "revoked" {
		return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(toConnectionView(connection, ""), i18n.ToLocalString(ctx, "Connection already revoked")))
	}

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	revoked, err := txQueries.RevokeAgentConnection(ctx.Context(), connectionId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := txQueries.RevokeConnectionTokens(ctx.Context(), connectionId); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if _, err := txQueries.UpdateAgentStatus(ctx.Context(), repository.UpdateAgentStatusParams{
		ID:          connection.AgentID,
		WorkspaceID: workspaceId,
		Status:      "archived",
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := txQueries.CancelPendingApprovalsForAgent(ctx.Context(), connection.AgentID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(repository.AgentEventConnectionRevoked, utils.GetUserEmailFromCtx(ctx), workspaceId, repository.AgentObjectType, repository.LogData{
		"agent_id":  connection.AgentID.String(),
		"owner_id":  connection.UserID.String(),
		"client_id": connection.ClientID.String(),
	})
	notifications.NotifyAgentUser(ctx.Context(), queries, workspaceId, connection.UserID, "Connection revoked",
		"An external agent connection was revoked.", fmt.Sprintf("/app/%s/connections", workspaceId), connection.AgentID)

	view := toConnectionView(revoked, "")
	view.CreatedAt = connection.CreatedAt
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(view, i18n.ToLocalString(ctx, "Connection revoked")))
}
