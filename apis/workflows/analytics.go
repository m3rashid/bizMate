package workflows

import (
	"sort"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type workflowFailureReason struct {
	Error    string `json:"error"`
	Failures int64  `json:"failures"`
}

type workflowAnalytics struct {
	WorkflowID uuid.UUID               `json:"workflow_id"`
	TotalRuns  int64                   `json:"total_runs"`
	Succeeded  int64                   `json:"succeeded"`
	Failed     int64                   `json:"failed"`
	Canceled   int64                   `json:"canceled"`
	AvgSeconds float64                 `json:"avg_seconds"`
	TopErrors  []workflowFailureReason `json:"top_errors"`
}

func getWorkflowAnalytics(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)

	params := repository.GetWorkflowRunAnalyticsParams{WorkspaceID: workspaceId}
	reasonParams := repository.GetWorkflowFailureReasonsParams{WorkspaceID: workspaceId}
	if raw := ctx.Query("workflow_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid Workflow ID"))
		}
		params.WorkflowID = pgtype.UUID{Bytes: id, Valid: true}
		reasonParams.WorkflowID = params.WorkflowID
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	rows, err := queries.GetWorkflowRunAnalytics(ctx.Context(), params)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	reasons, err := queries.GetWorkflowFailureReasons(ctx.Context(), reasonParams)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	byWorkflow := map[uuid.UUID]*workflowAnalytics{}
	for _, row := range rows {
		byWorkflow[row.WorkflowID] = &workflowAnalytics{
			WorkflowID: row.WorkflowID,
			TotalRuns:  row.TotalRuns,
			Succeeded:  row.Succeeded,
			Failed:     row.Failed,
			Canceled:   row.Canceled,
			AvgSeconds: row.AvgSeconds,
			TopErrors:  []workflowFailureReason{},
		}
	}
	for _, reason := range reasons {
		entry, ok := byWorkflow[reason.WorkflowID]
		if !ok || reason.Error == nil {
			continue
		}
		entry.TopErrors = append(entry.TopErrors, workflowFailureReason{Error: *reason.Error, Failures: reason.Failures})
	}

	analytics := make([]*workflowAnalytics, 0, len(byWorkflow))
	for _, entry := range byWorkflow {
		analytics = append(analytics, entry)
	}
	sort.Slice(analytics, func(i, j int) bool { return analytics[i].TotalRuns > analytics[j].TotalRuns })

	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(analytics, i18n.ToLocalString(ctx, "Workflow analytics fetched successfully")))
}
