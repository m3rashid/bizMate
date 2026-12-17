package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	agentdomain "bizMate/agents"
	"bizMate/apis/permissions"
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/jobs"
	"bizMate/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func createAgentRun(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(r, queries)
	if err != nil {
		return err
	}
	if agent.Status != "active" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "This agent is paused"))
	}
	// the workspace policy is the gate, not just the agent row: a paused workspace must not spend model calls or credits
	policy, err := queries.GetWorkspaceAgentPolicy(r.Context(), agent.WorkspaceID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !policy.Enabled) {
		return httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "Agents are not enabled in this workspace"))
	}
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	var req contracts.CreateAgentRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" || len(prompt) > 4000 {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Prompt must be between 1 and 4000 characters"))
	}

	runId, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	run, err := queries.CreateAgentRun(r.Context(), repository.CreateAgentRunParams{
		ID:          runId,
		AgentID:     agent.ID,
		WorkspaceID: agent.WorkspaceID,
		OwnerID:     agent.OwnerID,
		Trigger:     "manual",
		Prompt:      prompt,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(repository.AgentEventRunProposed, "", agent.WorkspaceID, repository.AgentObjectType, repository.LogData{
		"agent_id": agent.ID.String(), "owner_id": agent.OwnerID.String(), "run_id": run.ID.String(),
	})
	agentdomain.StartRun(r.Context(), queries, run.ID)

	httpx.SendJSON(w, http.StatusCreated,
		httpx.SendResponse(contracts.AgentRunFromModel(run), i18n.ToLocalStringCtx(r.Context(), "Agent run started")),
	)
	return nil
}

func cancelAgentRun(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	run, _, err := loadRunForActor(r, queries)
	if err != nil {
		return err
	}

	canceled, err := queries.CancelAgentRun(r.Context(), run.ID)
	if err == pgx.ErrNoRows {
		return httpx.NewError(http.StatusConflict, i18n.ToLocalStringCtx(r.Context(), "This run cannot be canceled"))
	}
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := queries.CancelApprovalsForRun(r.Context(), run.ID); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.AgentRunFromModel(canceled), i18n.ToLocalStringCtx(r.Context(), "Agent run canceled")),
	)
	return nil
}

func listAgentRuns(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(r, queries)
	if err != nil {
		return err
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 50 {
		limit = 20
	}

	runs, err := queries.ListAgentRuns(r.Context(), repository.ListAgentRunsParams{
		AgentID: agent.ID,
		Limit:   int32(limit),
		Offset:  int32((page - 1) * limit),
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.AgentRunsFromModels(runs), i18n.ToLocalStringCtx(r.Context(), "Agent runs fetched successfully")),
	)
	return nil
}

func getAgentRun(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	run, _, err := loadRunForActor(r, queries)
	if err != nil {
		return err
	}

	events, err := agentdomain.RunStore{Queries: queries}.EventsAfter(r.Context(), run.ID, 0)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.AgentRunDetailFromModels(run, events), i18n.ToLocalStringCtx(r.Context(), "Agent run fetched successfully")),
	)
	return nil
}

func streamAgentRun(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	run, _, err := loadRunForActor(r, queries)
	if err != nil {
		return err
	}

	lastSeq := int32(0)
	if raw := r.Header.Get("Last-Event-ID"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			lastSeq = int32(parsed)
		}
	}

	wake, unsubscribe := agentdomain.RunHub.Subscribe(run.ID)
	defer unsubscribe()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")

	store := agentdomain.RunStore{Queries: queries}
	flusher := http.NewResponseController(w)
	lastHeartbeat := time.Now()
	ctx := r.Context()
	for {
		events, err := store.EventsAfter(ctx, run.ID, lastSeq)
		if err != nil {
			return nil
		}
		for _, event := range events {
			raw, err := json.Marshal(contracts.AgentStreamEvent{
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
			if err := flusher.Flush(); err != nil {
				return nil
			}
		}

		current, err := queries.GetAgentRun(ctx, run.ID)
		terminal := err == nil && (current.Status == "success" || current.Status == "failed" || current.Status == "canceled")
		if terminal && len(events) == 0 {
			return nil
		}

		// poll as a fallback for a NOTIFY that arrived before subscribing; the wake channel makes the common case immediate
		select {
		case <-wake:
		case <-time.After(500 * time.Millisecond):
		case <-ctx.Done():
			return nil
		}
		if time.Since(lastHeartbeat) >= 15*time.Second {
			fmt.Fprint(w, ": heartbeat\n\n")
			if err := flusher.Flush(); err != nil {
				return nil
			}
			lastHeartbeat = time.Now()
		}
	}
}

// loadRunForActor returns a run in this workspace if the caller owns its agent or can manage agents.
func loadRunForActor(r *http.Request, queries *repository.Queries) (repository.AgentRun, repository.Agent, error) {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return repository.AgentRun{}, repository.Agent{}, httpx.NewError(http.StatusUnauthorized)
	}

	runId, err := shared.StringToUuid(r.PathValue("runId"))
	if err != nil {
		return repository.AgentRun{}, repository.Agent{}, httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid run ID"))
	}

	run, err := queries.GetAgentRunForWorkspace(r.Context(), repository.GetAgentRunForWorkspaceParams{
		ID:          runId,
		WorkspaceID: workspaceId,
	})
	if err == pgx.ErrNoRows {
		return repository.AgentRun{}, repository.Agent{}, httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Agent run not found"))
	}
	if err != nil {
		return repository.AgentRun{}, repository.Agent{}, httpx.NewError(http.StatusInternalServerError)
	}

	agent, err := queries.GetAgentById(r.Context(), run.AgentID)
	if err != nil {
		return repository.AgentRun{}, repository.Agent{}, httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Agent not found"))
	}
	if agent.OwnerID != userId && !permissions.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		return repository.AgentRun{}, repository.Agent{}, httpx.NewError(http.StatusForbidden, i18n.ToLocalStringCtx(r.Context(), "You cannot access this agent run"))
	}

	return run, agent, nil
}
