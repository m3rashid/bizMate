package mcp

import (
	"bizMate/agents"
	agentmcp "bizMate/mcp"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

func Setup(app *fiber.App) {
	app.Post("/mcp", handle)
}

func handle(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	session, err := agentmcp.ResolveBearer(ctx.Context(), queries, ctx.Get("Authorization"))
	if err != nil {
		ctx.Set("WWW-Authenticate", `Bearer resource_metadata="`+utils.Env.OAuthServerIssuerUrl+`/.well-known/oauth-protected-resource"`)
		return ctx.SendStatus(fiber.StatusUnauthorized)
	}

	_ = queries.TouchAgentConnection(ctx.Context(), session.ConnectionID)

	server := agentmcp.Server{Registry: agents.DefaultRegistry(), Queries: queries}
	response := server.Handle(ctx.Context(), session, ctx.Body())
	if len(response) == 0 {
		return ctx.SendStatus(fiber.StatusAccepted)
	}

	ctx.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return ctx.Status(fiber.StatusOK).Send(response)
}
