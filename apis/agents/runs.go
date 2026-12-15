package agents

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	agentdomain "bizMate/agents"
	"bizMate/apis/permissions"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type createAgentRunRequest struct {
	Prompt string `json:"prompt"`
}

func createAgentRun(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(ctx, queries)
	if err != nil {
		return err
	}
	if agent.Status != "active" {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "This agent is paused"))
	}

	var req createAgentRunRequest
	if err := ctx.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid request body"))
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" || len(prompt) > 4000 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Prompt must be between 1 and 4000 characters"))
	}

	runId, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	run, err := queries.CreateAgentRun(ctx.Context(), repository.CreateAgentRunParams{
		ID:          runId,
		AgentID:     agent.ID,
		WorkspaceID: agent.WorkspaceID,
		OwnerID:     agent.OwnerID,
		Trigger:     "manual",
		Prompt:      prompt,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	go utils.LogInfo(repository.AgentEventRunProposed, "", agent.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": agent.ID.String(), "owner_id": agent.OwnerID.String(), "run_id": run.ID.String(),
	})
	agentdomain.StartRun(ctx.Context(), queries, run.ID)

	return ctx.Status(fiber.StatusCreated).JSON(
		utils.SendResponse(run, i18n.ToLocalString(ctx, "Agent run started")),
	)
}

func cancelAgentRun(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	run, _, err := loadRunForActor(ctx, queries)
	if err != nil {
		return err
	}

	canceled, err := queries.CancelAgentRun(ctx.Context(), run.ID)
	if err == pgx.ErrNoRows {
		return fiber.NewError(fiber.StatusConflict, i18n.ToLocalString(ctx, "This run cannot be canceled"))
	}
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := queries.CancelApprovalsForRun(ctx.Context(), run.ID); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(canceled, i18n.ToLocalString(ctx, "Agent run canceled")),
	)
}

func listAgentRuns(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(ctx, queries)
	if err != nil {
		return err
	}

	page, _ := strconv.Atoi(ctx.Query("page", "1"))
	limit, _ := strconv.Atoi(ctx.Query("limit", "20"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 50 {
		limit = 20
	}

	runs, err := queries.ListAgentRuns(ctx.Context(), repository.ListAgentRunsParams{
		AgentID: agent.ID,
		Limit:   int32(limit),
		Offset:  int32((page - 1) * limit),
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if runs == nil {
		runs = []repository.AgentRun{}
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(runs, i18n.ToLocalString(ctx, "Agent runs fetched successfully")),
	)
}

func getAgentRun(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	run, _, err := loadRunForActor(ctx, queries)
	if err != nil {
		return err
	}

	events, err := agentdomain.RunStore{Queries: queries}.EventsAfter(ctx.Context(), run.ID, 0)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if events == nil {
		events = []repository.AgentRunEvent{}
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(map[string]interface{}{"run": run, "events": events}, i18n.ToLocalString(ctx, "Agent run fetched successfully")),
	)
}

type sseEvent struct {
	Seq       int32           `json:"seq"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
	CreatedAt time.Time       `json:"createdAt"`
}

func streamAgentRun(ctx *fiber.Ctx) error {
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	run, _, err := loadRunForActor(ctx, queries)
	if err != nil {
		return err
	}

	lastSeq := int32(0)
	if raw := ctx.Get("Last-Event-ID"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			lastSeq = int32(parsed)
		}
	}

	wake, unsubscribe := agentdomain.RunHub.Subscribe(run.ID)
	defer unsubscribe()

	ctx.Set("Content-Type", "text/event-stream")
	ctx.Set("Cache-Control", "no-cache")
	ctx.Set("Connection", "keep-alive")

	store := agentdomain.RunStore{Queries: queries}
	lastHeartbeat := time.Now()
	ctx.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		for {
			events, err := store.EventsAfter(context.Background(), run.ID, lastSeq)
			if err != nil {
				return
			}
			for _, event := range events {
				raw, err := json.Marshal(sseEvent{
					Seq:       event.Seq,
					Type:      event.Type,
					Payload:   event.Payload,
					CreatedAt: event.CreatedAt.Time,
				})
				if err != nil {
					continue
				}
				fmt.Fprintf(w, "id: %d\ndata: %s\n\n", event.Seq, raw)
				lastSeq = event.Seq
			}
			if len(events) > 0 {
				if err := w.Flush(); err != nil {
					return
				}
			}

			current, err := queries.GetAgentRun(context.Background(), run.ID)
			terminal := err == nil && (current.Status == "success" || current.Status == "failed" || current.Status == "canceled")
			if terminal && len(events) == 0 {
				return
			}

			// poll as a fallback for a NOTIFY that arrived before subscribing;
			// the wake channel makes the common case immediate
			select {
			case <-wake:
			case <-time.After(500 * time.Millisecond):
			}
			if time.Since(lastHeartbeat) >= 15*time.Second {
				fmt.Fprint(w, ": heartbeat\n\n")
				if err := w.Flush(); err != nil {
					return
				}
				lastHeartbeat = time.Now()
			}
		}
	})

	return nil
}

// loadRunForActor returns a run in this workspace if the caller owns its agent
// or can manage agents.
func loadRunForActor(ctx *fiber.Ctx, queries *repository.Queries) (repository.AgentRun, repository.Agent, error) {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return repository.AgentRun{}, repository.Agent{}, fiber.NewError(fiber.StatusUnauthorized)
	}

	runId, err := utils.StringToUuid(ctx.Params("runId"))
	if err != nil {
		return repository.AgentRun{}, repository.Agent{}, fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid run ID"))
	}

	run, err := queries.GetAgentRunForWorkspace(ctx.Context(), repository.GetAgentRunForWorkspaceParams{
		ID:          runId,
		WorkspaceID: workspaceId,
	})
	if err == pgx.ErrNoRows {
		return repository.AgentRun{}, repository.Agent{}, fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Agent run not found"))
	}
	if err != nil {
		return repository.AgentRun{}, repository.Agent{}, fiber.NewError(fiber.StatusInternalServerError)
	}

	agent, err := queries.GetAgentById(ctx.Context(), run.AgentID)
	if err != nil {
		return repository.AgentRun{}, repository.Agent{}, fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Agent not found"))
	}
	if agent.OwnerID != userId && !permissions.HasPermission(ctx, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return repository.AgentRun{}, repository.Agent{}, fiber.NewError(fiber.StatusForbidden, i18n.ToLocalString(ctx, "You cannot access this agent run"))
	}

	return run, agent, nil
}
