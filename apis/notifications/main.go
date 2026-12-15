package notifications

import (
	"net/http"

	"bizMate/utils"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	utils.Route(mux, "GET "+initialRoute+"/all", utils.Handler(listNotifications), utils.CheckAuthWithWorkspace)
	utils.Route(mux, "GET "+initialRoute+"/unread-count", utils.Handler(getUnreadNotificationCount), utils.CheckAuthWithWorkspace)
	utils.Route(mux, "GET "+initialRoute+"/preferences", utils.Handler(getNotificationPreferences), utils.CheckAuthWithWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/preferences", utils.Handler(updateNotificationPreference), utils.CheckAuthWithWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/read-all", utils.Handler(markAllNotificationsRead), utils.CheckAuthWithWorkspace)
	utils.Route(mux, "POST "+initialRoute+"/{notificationId}/read", utils.Handler(markNotificationRead), utils.CheckAuthWithWorkspace)
}
