package dashboard

import (
	"net/http"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func getWorkspaceDashboard(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	var dashboardResponse contracts.DashboardResponse

	formCounts, err := queries.CountFormsInWorkspace(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	getFormCounts(&dashboardResponse, formCounts)

	usersCount, err := queries.CountUsersInWorkspace(r.Context(), workspaceId)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	dashboardResponse.Users = usersCount

	openTasks, err := queries.CountOpenTasksAssignedToUser(r.Context(), repository.CountOpenTasksAssignedToUserParams{WorkspaceID: workspaceId, UserID: userId})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	weekStart, weekEnd := currentWeekRange(time.Now())
	thisWeek, err := queries.ListTasksAssignedToUserDueBetween(r.Context(), repository.ListTasksAssignedToUserDueBetweenParams{
		WorkspaceID: workspaceId,
		UserID:      userId,
		DueDate:     pgtype.Timestamptz{Time: weekStart, Valid: true},
		DueDate_2:   pgtype.Timestamptz{Time: weekEnd, Valid: true},
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	overdueTasks, err := queries.CountOverdueTasksAssignedToUser(r.Context(), repository.CountOverdueTasksAssignedToUserParams{
		WorkspaceID: workspaceId,
		UserID:      userId,
		DueDate:     pgtype.Timestamptz{Time: time.Now(), Valid: true},
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	dashboardResponse.Tasks = contracts.DashboardTaskSummary{Open: openTasks, DueThisWeek: int64(len(thisWeek)), Overdue: overdueTasks, ThisWeek: []contracts.DashboardTaskPreview{}}
	for i, task := range thisWeek {
		if i >= 5 {
			break
		}
		preview := contracts.DashboardTaskPreview{ID: task.ID, Title: task.Title, Status: task.Status}
		if task.DueDate.Valid {
			due := task.DueDate.Time
			preview.DueDate = &due
		}
		dashboardResponse.Tasks.ThisWeek = append(dashboardResponse.Tasks.ThisWeek, preview)
	}

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(dashboardResponse, i18n.ToLocalStringCtx(r.Context(), "Dashboard data fetched successfully")))
	return nil
}

func getFormCounts(dashboardResponse *contracts.DashboardResponse, formCounts []repository.CountFormsInWorkspaceRow) {
	var activeFormCount int64 = 0
	var inactiveFormCount int64 = 0

	for _, formCount := range formCounts {
		// a NULL active flag (legacy rows or an omitted create field) counts as inactive
		if formCount.Active != nil && *formCount.Active {
			activeFormCount += formCount.Count
		} else {
			inactiveFormCount += formCount.Count
		}
	}

	dashboardResponse.Form = contracts.DashboardFormCounts{Active: activeFormCount, Inactive: inactiveFormCount}
}
