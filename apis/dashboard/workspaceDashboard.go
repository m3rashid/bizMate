package dashboard

import (
	"time"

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
	var dashboardResponse DashboardResponse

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

	onboardingCounts, err := queries.GetWorkspaceOnboardingCounts(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	mongoConn, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	responseStats, err := repository.GetWorkspaceResponseStats(ctx.Context(), mongoConn, workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	dashboardResponse.Activation = ActivationResponse{
		Members:         onboardingCounts.Members,
		PendingInvites:  onboardingCounts.PendingInvites,
		Forms:           onboardingCounts.Forms,
		Responses:       responseStats.Count,
		Activated:       responseStats.FirstAt != nil,
		FirstResponseAt: responseStats.FirstAt,
	}

	formTimes, err := queries.ListWorkspaceFormTimes(ctx.Context(), workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	firstResponses, err := repository.GetFormFirstResponses(ctx.Context(), mongoConn, workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	triageStats, err := repository.GetFormResponseTriageStats(ctx.Context(), mongoConn, workspaceId)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	dashboardResponse.Loop = buildLoopHealth(formTimes, firstResponses, triageStats)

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
	dashboardResponse.Tasks = TaskSummaryResponse{Open: openTasks, DueThisWeek: int64(len(thisWeek)), Overdue: overdueTasks, ThisWeek: []TaskPreview{}}
	for i, task := range thisWeek {
		if i >= 5 {
			break
		}
		preview := TaskPreview{ID: task.ID, Title: task.Title, Status: task.Status}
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

func getFormCounts(dashboardResponse *DashboardResponse, formCounts []repository.CountFormsInWorkspaceRow) {
	var activeFormCount int64 = 0
	var inactiveFormCount int64 = 0

	for _, formCount := range formCounts {
		if *formCount.Active {
			activeFormCount = formCount.Count
		} else {
			inactiveFormCount = formCount.Count
		}
	}

	dashboardResponse.Form = FormResponse{Active: activeFormCount, Inactive: inactiveFormCount}
}
