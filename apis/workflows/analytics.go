package workflows

import (
	"net/http"
	"sort"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func getWorkflowAnalytics(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())

	params := repository.GetWorkflowRunAnalyticsParams{WorkspaceID: workspaceId}
	reasonParams := repository.GetWorkflowFailureReasonsParams{WorkspaceID: workspaceId}
	if raw := r.URL.Query().Get("workflow_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid Workflow ID"))
		}
		params.WorkflowID = pgtype.UUID{Bytes: id, Valid: true}
		reasonParams.WorkflowID = params.WorkflowID
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	rows, err := queries.GetWorkflowRunAnalytics(r.Context(), params)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	reasons, err := queries.GetWorkflowFailureReasons(r.Context(), reasonParams)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	byWorkflow := map[uuid.UUID]*contracts.WorkflowAnalytics{}
	for _, row := range rows {
		byWorkflow[row.WorkflowID] = &contracts.WorkflowAnalytics{
			WorkflowID: row.WorkflowID,
			TotalRuns:  row.TotalRuns,
			Succeeded:  row.Succeeded,
			Failed:     row.Failed,
			Canceled:   row.Canceled,
			AvgSeconds: row.AvgSeconds,
			TopErrors:  []contracts.WorkflowFailureReason{},
		}
	}
	for _, reason := range reasons {
		entry, ok := byWorkflow[reason.WorkflowID]
		if !ok || reason.Error == nil {
			continue
		}
		entry.TopErrors = append(entry.TopErrors, contracts.WorkflowFailureReason{Error: *reason.Error, Failures: reason.Failures})
	}

	analytics := make([]*contracts.WorkflowAnalytics, 0, len(byWorkflow))
	for _, entry := range byWorkflow {
		analytics = append(analytics, entry)
	}
	sort.Slice(analytics, func(i, j int) bool { return analytics[i].TotalRuns > analytics[j].TotalRuns })

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(analytics, i18n.ToLocalStringCtx(r.Context(), "Workflow analytics fetched successfully")))
	return nil
}
