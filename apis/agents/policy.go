package agents

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/jobs"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var validExternalPolicies = map[string]bool{
	"closed":    true,
	"allowlist": true,
	"open":      true,
}

func defaultPolicyResponse(workspaceId uuid.UUID) contracts.WorkspaceAgentPolicy {
	return contracts.WorkspaceAgentPolicy{
		WorkspaceID:          workspaceId,
		Enabled:              false,
		ExternalPolicy:       "allowlist",
		ForbiddenObjectTypes: json.RawMessage("[]"),
		ApprovalFloor:        json.RawMessage("[]"),
		PoolLimit:            0,
		PeriodStart:          firstOfMonth().Format("2006-01-02"),
	}
}

func firstOfMonth() time.Time {
	now := time.Now().UTC()
	return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func getWorkspacePolicy(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	row, err := queries.GetWorkspaceAgentPolicy(r.Context(), workspaceId)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.SendJSON(w, http.StatusOK,
			httpx.SendResponse(defaultPolicyResponse(workspaceId), i18n.ToLocalStringCtx(r.Context(), "Agent policy fetched successfully")),
		)
		return nil
	}
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.WorkspaceAgentPolicyFromModel(row), i18n.ToLocalStringCtx(r.Context(), "Agent policy fetched successfully")),
	)
	return nil
}

func updateWorkspacePolicy(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusUnauthorized)
	}

	var req contracts.UpdateWorkspacePolicyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid request body"))
	}
	if req.ExternalPolicy == "" {
		req.ExternalPolicy = "allowlist"
	}
	if !validExternalPolicies[req.ExternalPolicy] {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid external connections policy"))
	}
	if req.PoolLimit < 0 {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Credit pool cannot be negative"))
	}
	for _, objectType := range req.ForbiddenObjectTypes {
		if !knownObjectTypes[objectType] {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown object type"))
		}
	}
	for _, objectType := range req.ApprovalFloor {
		if !knownObjectTypes[objectType] {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown object type"))
		}
	}

	// the billing period is system-owned: the first of the month in UTC
	periodStart := firstOfMonth()

	forbidden, err := json.Marshal(append([]string{}, req.ForbiddenObjectTypes...))
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	floor, err := json.Marshal(append([]string{}, req.ApprovalFloor...))
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	// closing external access also cuts live connections: tokens carry the old consent for a refresh lifetime; revoke first.
	if req.ExternalPolicy == "closed" {
		if err := queries.RevokeWorkspaceConnectionTokens(r.Context(), workspaceId); err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
	}

	row, err := queries.UpsertWorkspaceAgentPolicy(r.Context(), repository.UpsertWorkspaceAgentPolicyParams{
		WorkspaceID:          workspaceId,
		Enabled:              req.Enabled,
		ExternalPolicy:       req.ExternalPolicy,
		ForbiddenObjectTypes: forbidden,
		ApprovalFloor:        floor,
		PoolLimit:            req.PoolLimit,
		PeriodStart:          pgtype.Date{Time: periodStart, Valid: true},
		BackgroundEnabled:    req.BackgroundEnabled,
		BackgroundLimit:      req.BackgroundLimit,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	// existing accounts for the period must see the new pool limit immediately
	period := pgtype.Date{Time: firstOfMonth(), Valid: true}
	for _, kind := range []string{"pool", "background"} {
		limit := req.PoolLimit
		if kind == "background" {
			limit = req.BackgroundLimit
		}
		_ = queries.UpdateWorkspaceAccountLimit(r.Context(), repository.UpdateWorkspaceAccountLimitParams{
			WorkspaceID: workspaceId,
			Kind:        kind,
			Limit:       limit,
			PeriodStart: period,
		})
	}
	// allowances that were never customized follow the pool, or members keep the old default
	if err := queries.SyncDefaultAllowanceLimits(r.Context(), repository.SyncDefaultAllowanceLimitsParams{
		NewLimit:    req.PoolLimit,
		WorkspaceID: workspaceId,
		PeriodStart: period,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	go jobs.LogInfo(repository.AgentEventPolicyUpdated, authn.UserEmailFromContext(r.Context()), workspaceId, repository.AgentObjectType, repository.LogData{
		"enabled": req.Enabled,
	})

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.WorkspaceAgentPolicyFromModel(row), i18n.ToLocalStringCtx(r.Context(), "Agent policy updated successfully")),
	)
	return nil
}
