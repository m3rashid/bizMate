package dashboard

import (
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func getWorkspaceDashboard(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	queries := repository.New(pgConn)
	var dashboardResponse contracts.DashboardResponse

	formCounts, err := queries.CountFormsInWorkspace(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	getFormCounts(&dashboardResponse, formCounts)

	usersCount, err := queries.CountUsersInWorkspace(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	dashboardResponse.Users = usersCount

	openTasks, err := queries.CountOpenTasksAssignedToUser(ctx.Context(), repository.CountOpenTasksAssignedToUserParams{WorkspaceID: workspaceId, UserID: userId})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	weekStart, weekEnd := currentWeekRange(time.Now())
	thisWeek, err := queries.ListTasksAssignedToUserDueBetween(ctx.Context(), repository.ListTasksAssignedToUserDueBetweenParams{
		WorkspaceID: workspaceId,
		UserID:      userId,
		DueDate:     pgtype.Timestamptz{Time: weekStart, Valid: true},
		DueDate_2:   pgtype.Timestamptz{Time: weekEnd, Valid: true},
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	overdueTasks, err := queries.CountOverdueTasksAssignedToUser(ctx.Context(), repository.CountOverdueTasksAssignedToUserParams{
		WorkspaceID: workspaceId,
		UserID:      userId,
		DueDate:     pgtype.Timestamptz{Time: time.Now(), Valid: true},
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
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

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(dashboardResponse, i18n.ToLocalString(ctx, "Dashboard data fetched successfully")),
	)
}

func getFormCounts(dashboardResponse *contracts.DashboardResponse, formCounts []repository.CountFormsInWorkspaceRow) {
	var activeFormCount int64 = 0
	var inactiveFormCount int64 = 0

	for _, formCount := range formCounts {
		if *formCount.Active {
			activeFormCount = formCount.Count
		} else {
			inactiveFormCount = formCount.Count
		}
	}

	dashboardResponse.Form = contracts.DashboardFormCounts{Active: activeFormCount, Inactive: inactiveFormCount}
}
