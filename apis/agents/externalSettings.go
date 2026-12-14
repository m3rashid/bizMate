package agents

import (
	"errors"

	"bizMate/i18n"
	"bizMate/repository"
	oauthdomain "bizMate/services/oauth"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type allowedClientView struct {
	ClientID        uuid.UUID `json:"client_id"`
	ClientName      string    `json:"client_name"`
	MaxScopes       []string  `json:"max_scopes"`
	RequireApproval bool      `json:"require_approval"`
	Status          string    `json:"status"`
}

type pendingClientView struct {
	ID           uuid.UUID `json:"id"`
	Name         string    `json:"name"`
	RedirectURIs []string  `json:"redirect_uris"`
	CreatedAt    string    `json:"created_at"`
}

func getExternalClients(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	allowedRows, err := queries.ListAllowedClients(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	allowed := []allowedClientView{}
	for _, row := range allowedRows {
		allowed = append(allowed, allowedClientView{
			ClientID:        row.ClientID,
			ClientName:      row.ClientName,
			MaxScopes:       unmarshalScopes(row.MaxScopes),
			RequireApproval: row.RequireApproval,
			Status:          row.ClientStatus,
		})
	}

	pendingRows, err := queries.ListPendingOAuthClients(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	pending := []pendingClientView{}
	for _, row := range pendingRows {
		createdAt := ""
		if row.CreatedAt.Valid {
			createdAt = row.CreatedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		}
		pending = append(pending, pendingClientView{
			ID:           row.ID,
			Name:         row.Name,
			RedirectURIs: unmarshalScopes(row.RedirectUris),
			CreatedAt:    createdAt,
		})
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(fiber.Map{"allowed": allowed, "pending": pending}, i18n.ToLocalString(ctx, "External clients fetched successfully")),
	)
}

type allowClientRequest struct {
	ClientID        string   `json:"client_id"`
	MaxScopes       []string `json:"max_scopes"`
	RequireApproval bool     `json:"require_approval"`
}

func allowClient(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	var req allowClientRequest
	if err := ctx.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}
	clientID, err := utils.StringToUuid(req.ClientID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid client ID"))
	}
	if err := oauthdomain.ValidateScopes(req.MaxScopes, oauthdomain.KnownScopes); err != nil || len(req.MaxScopes) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid scopes"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	client, err := queries.GetOAuthClient(ctx.Context(), clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Client not found"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	if client.Status != "approved" {
		if _, err := txQueries.UpdateOAuthClientStatus(ctx.Context(), repository.UpdateOAuthClientStatusParams{ID: clientID, Status: "approved"}); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	}
	if _, err := txQueries.UpsertAllowedClient(ctx.Context(), repository.UpsertAllowedClientParams{
		WorkspaceID:     workspaceId,
		ClientID:        clientID,
		MaxScopes:       marshalScopes(req.MaxScopes),
		RequireApproval: req.RequireApproval,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(repository.AgentEventPolicyUpdated, utils.GetUserEmailFromCtx(ctx), workspaceId, repository.AgentObjectType, repository.LogData{
		"client_id": clientID.String(),
	})

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(allowedClientView{
		ClientID: clientID, ClientName: client.Name, MaxScopes: req.MaxScopes, RequireApproval: req.RequireApproval, Status: "approved",
	}, i18n.ToLocalString(ctx, "External client allowed")))
}

type clientOnlyRequest struct {
	ClientID string `json:"client_id"`
}

func removeAllowedClient(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	var req clientOnlyRequest
	if err := ctx.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}
	clientID, err := utils.StringToUuid(req.ClientID)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid client ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if err := queries.DeleteAllowedClient(ctx.Context(), repository.DeleteAllowedClientParams{WorkspaceID: workspaceId, ClientID: clientID}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// removing the client forces re-consent: kill its live connections now
	connections, err := queries.ListAgentConnectionsForWorkspace(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	for _, connection := range connections {
		if connection.ClientID != clientID || connection.Status != "active" {
			continue
		}
		_, _ = queries.RevokeAgentConnection(ctx.Context(), connection.ID)
		_ = queries.RevokeConnectionTokens(ctx.Context(), connection.ID)
		_, _ = queries.UpdateAgentStatus(ctx.Context(), repository.UpdateAgentStatusParams{
			ID: connection.AgentID, WorkspaceID: workspaceId, Status: "archived",
		})
	}

	go utils.LogInfo(repository.AgentEventPolicyUpdated, utils.GetUserEmailFromCtx(ctx), workspaceId, repository.AgentObjectType, repository.LogData{
		"client_id": clientID.String(),
	})

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "External client removed")))
}

func approvePendingClient(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	clientID, err := utils.StringToUuid(ctx.Params("clientId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid client ID"))
	}
	var req struct {
		MaxScopes       []string `json:"max_scopes"`
		RequireApproval bool     `json:"require_approval"`
	}
	if err := ctx.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}
	if len(req.MaxScopes) == 0 {
		req.MaxScopes = []string{oauthdomain.ScopeRead}
	}
	if err := oauthdomain.ValidateScopes(req.MaxScopes, oauthdomain.KnownScopes); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid scopes"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	client, err := queries.GetOAuthClient(ctx.Context(), clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Client not found"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if client.WorkspaceID.Valid && uuid.UUID(client.WorkspaceID.Bytes) != workspaceId {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Client not found"))
	}

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	if _, err := txQueries.UpdateOAuthClientStatus(ctx.Context(), repository.UpdateOAuthClientStatusParams{ID: clientID, Status: "approved"}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Client not found"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if _, err := txQueries.UpsertAllowedClient(ctx.Context(), repository.UpsertAllowedClientParams{
		WorkspaceID:     workspaceId,
		ClientID:        clientID,
		MaxScopes:       marshalScopes(req.MaxScopes),
		RequireApproval: req.RequireApproval,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "External client approved")))
}

func rejectPendingClient(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	clientID, err := utils.StringToUuid(ctx.Params("clientId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid client ID"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	client, err := queries.GetOAuthClient(ctx.Context(), clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Client not found"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if client.WorkspaceID.Valid && uuid.UUID(client.WorkspaceID.Bytes) != workspaceId {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Client not found"))
	}
	if _, err := queries.UpdateOAuthClientStatus(ctx.Context(), repository.UpdateOAuthClientStatusParams{ID: clientID, Status: "rejected"}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "External client rejected")))
}
