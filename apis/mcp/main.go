package mcp

import (
	"bytes"
	"encoding/json"
	"time"

	"bizMate/agents"
	agentmcp "bizMate/mcp"
	"bizMate/repository"
	"bizMate/services/ratelimit"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

func Setup(app *fiber.App) {
	app.Post("/mcp", handle)
}

func toolName(body []byte) string {
	var call struct {
		Method string `json:"method"`
		Params struct {
			Name string `json:"name"`
		} `json:"params"`
	}
	if json.Unmarshal(body, &call) != nil {
		return ""
	}
	if call.Params.Name != "" {
		return call.Params.Name
	}
	return call.Method
}

func initializeCapabilities(body []byte) (agentmcp.Capabilities, bool) {
	var request struct {
		Method string `json:"method"`
		Params struct {
			Capabilities struct {
				Elicitation json.RawMessage `json:"elicitation"`
			} `json:"capabilities"`
		} `json:"params"`
	}
	if json.Unmarshal(body, &request) != nil || request.Method != "initialize" {
		return agentmcp.Capabilities{}, false
	}
	raw := request.Params.Capabilities.Elicitation
	return agentmcp.Capabilities{Elicitation: len(raw) > 0 && string(raw) != "null"}, true
}

func recordToolCall(ctx *fiber.Ctx, queries *repository.Queries, connectionID uuid.UUID, name, outcome string, duration time.Duration, throttled bool) {
	id, err := utils.GenerateUuidV7()
	if err != nil {
		return
	}
	_ = queries.InsertAgentToolCall(ctx.Context(), repository.InsertAgentToolCallParams{
		ID:           id,
		ConnectionID: connectionID,
		ToolName:     name,
		Outcome:      outcome,
		DurationMs:   int32(duration.Milliseconds()),
		Throttled:    throttled,
	})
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

	if token := ctx.Get("Mcp-Session-Id"); token != "" {
		if capabilities, ok := agentmcp.ParseSession(utils.Env.McpSessionSecret, token); ok {
			session.Capabilities = capabilities
		}
	}
	capabilities, isInitialize := initializeCapabilities(ctx.Body())
	if isInitialize && utils.Env.McpSessionSecret != "" {
		ctx.Set("Mcp-Session-Id", agentmcp.SignSession(utils.Env.McpSessionSecret, capabilities))
	}

	start := time.Now()

	limiter := ratelimit.Limiter{
		Queries:   queries,
		PerMinute: float64(utils.Env.AgentRateLimitPerMinute),
		Burst:     float64(utils.Env.AgentRateLimitBurst),
	}
	allowed, err := limiter.Allow(ctx.Context(), session.Actor.UserID, session.Actor.WorkspaceID)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if !allowed {
		recordToolCall(ctx, queries, session.ConnectionID, toolName(ctx.Body()), "throttled", time.Since(start), true)
		ctx.Set("Retry-After", "60")
		return ctx.SendStatus(fiber.StatusTooManyRequests)
	}

	_ = queries.TouchAgentConnection(ctx.Context(), session.ConnectionID)

	server := agentmcp.Server{Registry: agents.DefaultRegistry(), Queries: queries}
	response := server.Handle(ctx.Context(), session, ctx.Body())
	outcome := "ok"
	if bytes.Contains(response, []byte(`"error"`)) {
		outcome = "error"
	}
	recordToolCall(ctx, queries, session.ConnectionID, toolName(ctx.Body()), outcome, time.Since(start), false)
	if len(response) == 0 {
		return ctx.SendStatus(fiber.StatusAccepted)
	}

	ctx.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return ctx.Status(fiber.StatusOK).Send(response)
}
