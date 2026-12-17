package agents

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	agentdomain "bizMate/agents"
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"

	"github.com/jackc/pgx/v5/pgtype"
)

func createAgentSchedule(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(r, queries)
	if err != nil {
		return err
	}

	var req contracts.CreateScheduleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" || len(prompt) > 4000 {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Prompt must be between 1 and 4000 characters"))
	}
	timezone := strings.TrimSpace(req.Timezone)
	if timezone == "" {
		timezone = "UTC"
	}
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid timezone"))
	}
	next, err := agentdomain.ParseSchedule(req.Schedule, time.Now().In(location))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid schedule. Use 'every 30m', 'every 2h' or 'daily 09:00'."))
	}

	scheduleId, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	schedule, err := queries.CreateAgentSchedule(r.Context(), repository.CreateAgentScheduleParams{
		ID:          scheduleId,
		WorkspaceID: agent.WorkspaceID,
		AgentID:     agent.ID,
		Prompt:      prompt,
		Schedule:    strings.TrimSpace(req.Schedule),
		Timezone:    timezone,
		NextRunAt:   pgtype.Timestamptz{Time: next, Valid: true},
		CreatedByID: agent.OwnerID,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusCreated,
		httpx.SendResponse(contracts.AgentScheduleFromModel(schedule), i18n.ToLocalStringCtx(r.Context(), "Schedule created successfully")),
	)
	return nil
}

func listAgentSchedules(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(r, queries)
	if err != nil {
		return err
	}

	schedules, err := queries.ListAgentSchedulesForAgent(r.Context(), agent.ID)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.AgentSchedulesFromModels(schedules), i18n.ToLocalStringCtx(r.Context(), "Schedules fetched successfully")),
	)
	return nil
}

func deleteAgentSchedule(w http.ResponseWriter, r *http.Request) error {
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	agent, err := loadManageableAgent(r, queries)
	if err != nil {
		return err
	}
	scheduleId, err := shared.StringToUuid(r.PathValue("scheduleId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid schedule ID"))
	}

	if err := queries.DeleteAgentSchedule(r.Context(), repository.DeleteAgentScheduleParams{ID: scheduleId, AgentID: agent.ID}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Schedule deleted successfully")),
	)
	return nil
}
