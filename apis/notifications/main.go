package notifications

import (
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

func Setup(initialRoute string, app *fiber.App) {
	app.Get(initialRoute+"/all", utils.CheckAuthMiddlewareWithWorkspace, listNotifications)
	app.Get(initialRoute+"/unread-count", utils.CheckAuthMiddlewareWithWorkspace, getUnreadNotificationCount)
	app.Get(initialRoute+"/preferences", utils.CheckAuthMiddlewareWithWorkspace, getNotificationPreferences)
	app.Post(initialRoute+"/preferences", utils.CheckAuthMiddlewareWithWorkspace, updateNotificationPreference)
	app.Post(initialRoute+"/read-all", utils.CheckAuthMiddlewareWithWorkspace, markAllNotificationsRead)
	app.Post(initialRoute+"/:notificationId/read", utils.CheckAuthMiddlewareWithWorkspace, markNotificationRead)
}
