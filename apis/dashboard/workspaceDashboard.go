package dashboard

import (
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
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
	firstViews, err := repository.GetFormFirstViews(ctx.Context(), mongoConn, workspaceId)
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
	dashboardResponse.Loop = buildLoopHealth(formTimes, firstViews, firstResponses, triageStats)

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
