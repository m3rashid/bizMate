package notifications

import (
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

type updateNotificationPreferenceReqBody struct {
	Category string `json:"category" validate:"required"`
	InApp    *bool  `json:"in_app" validate:"required"`
	Email    *bool  `json:"email" validate:"required"`
}

func notificationQueries(ctx *fiber.Ctx) (*repository.Queries, uuid.UUID, uuid.UUID, error) {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return nil, uuid.Nil, uuid.Nil, fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Unauthorized"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return nil, uuid.Nil, uuid.Nil, fiber.NewError(fiber.StatusInternalServerError)
	}
	return repository.New(pgConn), userId, workspaceId, nil
}

func listNotifications(ctx *fiber.Ctx) error {
	queries, userId, workspaceId, err := notificationQueries(ctx)
	if err != nil {
		return err
	}

	paginationRes := utils.PaginationResponse[contracts.Notification]{}
	if err := paginationRes.ParseQuery(ctx, 100); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Incorrect Parameters"))
	}

	var category *string
	if raw := ctx.Query("category"); raw != "" {
		if !isNotificationCategory(raw) {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown notification category"))
		}
		category = &raw
	}

	docs, err := queries.ListNotifications(ctx.Context(), repository.ListNotificationsParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
		Limit:       paginationRes.Limit,
		Offset:      (paginationRes.CurrentPage - 1) * paginationRes.Limit,
		Category:    category,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	total, err := queries.CountNotifications(ctx.Context(), repository.CountNotificationsParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
		Category:    category,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.NotificationsFromModels(docs)
	paginationRes.TotalDocs = total
	paginationRes.BuildPaginationResponse()

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(paginationRes, i18n.ToLocalString(ctx, "Notifications fetched successfully")),
	)
}

func getUnreadNotificationCount(ctx *fiber.Ctx) error {
	queries, userId, workspaceId, err := notificationQueries(ctx)
	if err != nil {
		return err
	}

	count, err := queries.CountUnreadNotifications(ctx.Context(), repository.CountUnreadNotificationsParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(count, i18n.ToLocalString(ctx, "Unread notifications fetched successfully")),
	)
}

func markNotificationRead(ctx *fiber.Ctx) error {
	queries, userId, workspaceId, err := notificationQueries(ctx)
	if err != nil {
		return err
	}

	notificationId, err := utils.StringToUuid(ctx.Params("notificationId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid notification id"))
	}

	updated, err := queries.MarkNotificationRead(ctx.Context(), repository.MarkNotificationReadParams{
		ID:          notificationId,
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if updated == 0 {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Notification not found"))
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(notificationId, i18n.ToLocalString(ctx, "Notification marked as read")),
	)
}

func markAllNotificationsRead(ctx *fiber.Ctx) error {
	queries, userId, workspaceId, err := notificationQueries(ctx)
	if err != nil {
		return err
	}

	if err := queries.MarkAllNotificationsRead(ctx.Context(), repository.MarkAllNotificationsReadParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(nil, i18n.ToLocalString(ctx, "All notifications marked as read")),
	)
}

func getNotificationPreferences(ctx *fiber.Ctx) error {
	queries, userId, workspaceId, err := notificationQueries(ctx)
	if err != nil {
		return err
	}

	stored, err := queries.GetNotificationPreferences(ctx.Context(), repository.GetNotificationPreferencesParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	preferences := make([]contracts.NotificationPreference, 0, len(NotificationCategories))
	for _, category := range NotificationCategories {
		inApp, email := resolveNotificationDelivery(stored, category)
		preferences = append(preferences, contracts.NotificationPreference{Category: category, InApp: inApp, Email: email})
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(preferences, i18n.ToLocalString(ctx, "Notification preferences fetched successfully")),
	)
}

func updateNotificationPreference(ctx *fiber.Ctx) error {
	queries, userId, workspaceId, err := notificationQueries(ctx)
	if err != nil {
		return err
	}

	reqBody := updateNotificationPreferenceReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if !isNotificationCategory(reqBody.Category) {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown notification category"))
	}

	if err := queries.UpsertNotificationPreference(ctx.Context(), repository.UpsertNotificationPreferenceParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
		Category:    reqBody.Category,
		InApp:       *reqBody.InApp,
		Email:       *reqBody.Email,
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(contracts.NotificationPreference{Category: reqBody.Category, InApp: *reqBody.InApp, Email: *reqBody.Email},
			i18n.ToLocalString(ctx, "Notification preference updated successfully")),
	)
}
