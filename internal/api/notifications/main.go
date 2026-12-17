package notifications

import (
	"net/http"

	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	httpx.Route(mux, "GET "+initialRoute+"/all", httpx.Handler(listNotifications), authn.CheckAuthWithWorkspace)
	httpx.Route(mux, "GET "+initialRoute+"/unread-count", httpx.Handler(getUnreadNotificationCount), authn.CheckAuthWithWorkspace)
	httpx.Route(mux, "GET "+initialRoute+"/preferences", httpx.Handler(getNotificationPreferences), authn.CheckAuthWithWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/preferences", httpx.Handler(updateNotificationPreference), authn.CheckAuthWithWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/read-all", httpx.Handler(markAllNotificationsRead), authn.CheckAuthWithWorkspace)
	httpx.Route(mux, "POST "+initialRoute+"/{notificationId}/read", httpx.Handler(markNotificationRead), authn.CheckAuthWithWorkspace)
}
