package notifications

import (
	"net/http"
	"strconv"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	notificationservice "bizMate/services/notifications"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"

	"github.com/google/uuid"
)

func notificationQueries(r *http.Request) (*repository.Queries, uuid.UUID, uuid.UUID, error) {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return nil, uuid.Nil, uuid.Nil, httpx.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
	}
	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return nil, uuid.Nil, uuid.Nil, httpx.NewError(http.StatusInternalServerError)
	}
	return repository.New(pgConn), userId, workspaceId, nil
}

func listNotifications(w http.ResponseWriter, r *http.Request) error {
	queries, userId, workspaceId, err := notificationQueries(r)
	if err != nil {
		return err
	}

	paginationRes := httpx.PaginationResponse[contracts.Notification]{}
	query := r.URL.Query()
	page, _ := strconv.ParseInt(query.Get("page"), 10, 32)
	limit, _ := strconv.ParseInt(query.Get("limit"), 10, 32)
	if page == 0 {
		page = 1
	}
	if limit == 0 {
		limit = 10
	}
	paginationRes.Page = int32(page)
	paginationRes.Limit = int32(min(limit, int64(100)))

	var category *string
	if raw := query.Get("category"); raw != "" {
		if !isNotificationCategory(raw) {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown notification category"))
		}
		category = &raw
	}

	docs, err := queries.ListNotifications(r.Context(), repository.ListNotificationsParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
		Limit:       paginationRes.Limit,
		Offset:      (paginationRes.Page - 1) * paginationRes.Limit,
		Category:    category,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	total, err := queries.CountNotifications(r.Context(), repository.CountNotificationsParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
		Category:    category,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	paginationRes.Docs = contracts.NotificationsFromModels(docs)
	paginationRes.TotalDocs = total
	paginationRes.BuildPaginationResponse()

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(paginationRes, i18n.ToLocalStringCtx(r.Context(), "Notifications fetched successfully")),
	)
	return nil
}

func getUnreadNotificationCount(w http.ResponseWriter, r *http.Request) error {
	queries, userId, workspaceId, err := notificationQueries(r)
	if err != nil {
		return err
	}

	count, err := queries.CountUnreadNotifications(r.Context(), repository.CountUnreadNotificationsParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(count, i18n.ToLocalStringCtx(r.Context(), "Unread notifications fetched successfully")),
	)
	return nil
}

func markNotificationRead(w http.ResponseWriter, r *http.Request) error {
	queries, userId, workspaceId, err := notificationQueries(r)
	if err != nil {
		return err
	}

	notificationId, err := shared.StringToUuid(r.PathValue("notificationId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid notification id"))
	}

	updated, err := queries.MarkNotificationRead(r.Context(), repository.MarkNotificationReadParams{
		ID:          notificationId,
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if updated == 0 {
		return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Notification not found"))
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(notificationId, i18n.ToLocalStringCtx(r.Context(), "Notification marked as read")),
	)
	return nil
}

func markAllNotificationsRead(w http.ResponseWriter, r *http.Request) error {
	queries, userId, workspaceId, err := notificationQueries(r)
	if err != nil {
		return err
	}

	if err := queries.MarkAllNotificationsRead(r.Context(), repository.MarkAllNotificationsReadParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "All notifications marked as read")),
	)
	return nil
}

func getNotificationPreferences(w http.ResponseWriter, r *http.Request) error {
	queries, userId, workspaceId, err := notificationQueries(r)
	if err != nil {
		return err
	}

	stored, err := queries.GetNotificationPreferences(r.Context(), repository.GetNotificationPreferencesParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	preferences := make([]contracts.NotificationPreference, 0, len(NotificationCategories))
	for _, category := range NotificationCategories {
		inApp, email := notificationservice.ResolveNotificationDelivery(stored, category)
		preferences = append(preferences, contracts.NotificationPreference{Category: category, InApp: inApp, Email: email})
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(preferences, i18n.ToLocalStringCtx(r.Context(), "Notification preferences fetched successfully")),
	)
	return nil
}

func updateNotificationPreference(w http.ResponseWriter, r *http.Request) error {
	queries, userId, workspaceId, err := notificationQueries(r)
	if err != nil {
		return err
	}

	reqBody := contracts.UpdateNotificationPreferenceReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	if !isNotificationCategory(reqBody.Category) {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown notification category"))
	}

	if err := queries.UpsertNotificationPreference(r.Context(), repository.UpsertNotificationPreferenceParams{
		UserID:      userId,
		WorkspaceID: workspaceId,
		Category:    reqBody.Category,
		InApp:       *reqBody.InApp,
		Email:       *reqBody.Email,
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(contracts.NotificationPreference{Category: reqBody.Category, InApp: *reqBody.InApp, Email: *reqBody.Email},
			i18n.ToLocalStringCtx(r.Context(), "Notification preference updated successfully")),
	)
	return nil
}
