package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"bizMate/internal/api/authz"
	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/shared"
	"bizMate/internal/services/credits"
	"bizMate/internal/services/notifications"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func updateAllowance(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	var req contracts.UpdateAllowanceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Limit < 0 {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	targetUserID, err := shared.StringToUuid(req.UserID)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid user ID"))
	}

	queries := httpx.QueriesFromContext(r.Context())
	period := pgtype.Date{Time: credits.CurrentPeriod(), Valid: true}

	member, err := queries.IsUserWorkspaceMember(r.Context(), repository.IsUserWorkspaceMemberParams{
		UserID:      targetUserID,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if !member {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid user ID"))
	}

	// the allowance row and the account limit must move together
	tx, txQueries, err := httpx.BeginTx(r.Context())
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	if _, err := txQueries.UpsertUserAllowance(r.Context(), repository.UpsertUserAllowanceParams{
		WorkspaceID: workspaceId,
		UserID:      targetUserID,
		PeriodStart: period,
		Limit:       req.Limit,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := txQueries.UpdateAllowanceAccountLimit(r.Context(), repository.UpdateAllowanceAccountLimitParams{
		WorkspaceID: workspaceId,
		UserID:      pgtype.UUID{Bytes: targetUserID, Valid: true},
		Limit:       req.Limit,
		PeriodStart: period,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.AgentAllowanceUpdate{UserID: targetUserID, Limit: req.Limit}, i18n.ToLocalStringCtx(r.Context(), "Allowance updated successfully")),
	)
	return nil
}

// requestBudget tells the workspace owner that a member hit their allowance.
func requestBudget(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	queries := httpx.QueriesFromContext(r.Context())
	workspace, err := queries.GetWorkspaceById(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusNotFound)
	}
	if workspace.CreatedByID == userId {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "You control the workspace budget"))
	}

	notifications.NotifyAgentUser(r.Context(), queries, workspaceId, workspace.CreatedByID, "Agent budget requested",
		authn.UserEmailFromContext(r.Context())+" asked for more agent budget.", "/app/"+workspaceId.String()+"/usage", userId)
	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Request sent to your workspace admin")),
	)
	return nil
}

func getUsage(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	queries := httpx.QueriesFromContext(r.Context())

	period := pgtype.Date{Time: credits.CurrentPeriod(), Valid: true}

	policy, err := queries.GetWorkspaceAgentPolicy(r.Context(), workspaceId)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return httpx.NewError(http.StatusInternalServerError)
	}

	pool := repository.CreditAccount{}
	if row, err := queries.GetPoolAccount(r.Context(), repository.GetPoolAccountParams{WorkspaceID: workspaceId, PeriodStart: period}); err == nil {
		pool = row
	} else if errors.Is(err, pgx.ErrNoRows) {
		pool.Limit = policy.PoolLimit
	} else {
		return httpx.NewError(http.StatusInternalServerError)
	}

	allowance := repository.CreditAccount{}
	if row, err := queries.GetAllowanceAccount(r.Context(), repository.GetAllowanceAccountParams{
		WorkspaceID: workspaceId,
		UserID:      pgtype.UUID{Bytes: userId, Valid: true},
		PeriodStart: period,
	}); err == nil {
		allowance = row
	} else if errors.Is(err, pgx.ErrNoRows) {
		// no per-user allowance yet: the first run creates it from the pool, so report that default
		allowance.Limit = pool.Limit
	} else {
		return httpx.NewError(http.StatusInternalServerError)
	}

	background := repository.CreditAccount{}
	if row, err := queries.GetBackgroundAccount(r.Context(), repository.GetBackgroundAccountParams{WorkspaceID: workspaceId, PeriodStart: period}); err == nil {
		background = row
	} else if errors.Is(err, pgx.ErrNoRows) {
		background.Limit = policy.BackgroundLimit
	} else {
		return httpx.NewError(http.StatusInternalServerError)
	}

	var memberRows []repository.ListAllowanceAccountsForWorkspaceRow
	var agentRows []repository.ListAgentUsageForWorkspaceRow
	response := contracts.AgentUsage{
		PeriodStart: period.Time.Format("2006-01-02"),
		ResetDate:   period.Time.AddDate(0, 1, 0).Format("2006-01-02"),
		Pool:        contracts.AgentAccountUsageFromModel(pool),
		MyAllowance: contracts.AgentAccountUsageFromModel(allowance),
		Background:  contracts.AgentAccountUsageFromModel(background),
	}

	// admins see every member's allowance and the per-agent breakdown
	if authz.HasPermissionRequest(r, repository.AgentObjectType, repository.PermissionLevelUpdate) {
		users, err := queries.ListAllowanceAccountsForWorkspace(r.Context(), repository.ListAllowanceAccountsForWorkspaceParams{
			WorkspaceID: workspaceId,
			PeriodStart: period,
		})
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		memberRows = users
		usageUsers := contracts.AgentUsageUsersFromRows(users)
		response.Users = &usageUsers

		agents, err := queries.ListAgentUsageForWorkspace(r.Context(), repository.ListAgentUsageForWorkspaceParams{
			WorkspaceID: workspaceId,
			PeriodStart: period,
		})
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		agentRows = agents
		usageAgents := contracts.AgentUsageAgentsFromRows(agents)
		response.Agents = &usageAgents

		top := usageAgents
		if len(top) > 5 {
			top = top[:5]
		}
		response.TopConsumers = &top
	}

	if r.URL.Query().Get("format") == "csv" {
		var b strings.Builder
		b.WriteString("kind,id,name,limit,reserved,used\n")
		fmt.Fprintf(&b, "pool,,,%d,%d,%d\n", pool.Limit, pool.Reserved, pool.Used)
		fmt.Fprintf(&b, "allowance,%s,,%d,%d,%d\n", userId, allowance.Limit, allowance.Reserved, allowance.Used)
		fmt.Fprintf(&b, "background,,,%d,%d,%d\n", background.Limit, background.Reserved, background.Used)
		for _, user := range memberRows {
			fmt.Fprintf(&b, "user,%v,%s,%d,%d,%d\n", user.UserID, user.UserName, user.Limit, user.Reserved, user.Used)
		}
		for _, agent := range agentRows {
			fmt.Fprintf(&b, "agent,%v,%s,,,%d\n", agent.AgentID, agent.AgentName, agent.Used)
		}
		// written directly: httpx.SendString would override the csv content type
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", `attachment; filename="agent-usage.csv"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(b.String()))
		return nil
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(response, i18n.ToLocalStringCtx(r.Context(), "Agent usage fetched successfully")),
	)
	return nil
}
