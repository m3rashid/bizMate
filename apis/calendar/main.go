package calendar

import (
	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
)

func Setup(initialRoute string, app *fiber.App) {
	app.Get(initialRoute+"/month", utils.CheckAuthMiddlewareWithWorkspace, getCalendarEventsByMonth)

	app.Get("/api/calendar/feed/:token", getCalendarFeed)

	app.Get(initialRoute+"/ics", utils.CheckAuthMiddlewareWithWorkspace, exportCalendarICS)

	app.Get(initialRoute+"/feed", utils.CheckAuthMiddlewareWithWorkspace, getCalendarFeedToken)

	app.Post(
		initialRoute+"/import",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.CalendarEventObjectType, repository.PermissionLevelCreate),
		importCalendarICS,
	)

	app.Get(initialRoute+"/week", utils.CheckAuthMiddlewareWithWorkspace, getCalendarEventsByWeek)

	app.Get(initialRoute+"/day", utils.CheckAuthMiddlewareWithWorkspace, getCalendarEventsByDay)

	app.Post(
		initialRoute+"/find-time",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.CalendarEventObjectType, repository.PermissionLevelRead),
		findCalendarTime,
	)

	app.Get(initialRoute+"/single/:eventId", utils.CheckAuthMiddlewareWithWorkspace, getSingleCalendarEventById)

	app.Post(
		initialRoute+"/invite/respond",
		utils.CheckAuthMiddlewareWithWorkspace,
		respondToCalendarInvite,
	)

	app.Post(
		initialRoute+"/create",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.CalendarEventObjectType, repository.PermissionLevelCreate),
		createCalendarEvent,
	)

	app.Post(
		initialRoute+"/update",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.CalendarEventObjectType, repository.PermissionLevelUpdate),
		updateCalendarEvent,
	)

	app.Post(
		initialRoute+"/delete/:eventId",
		utils.CheckAuthMiddlewareWithWorkspace,
		permissions.CheckPermissionMiddleware(repository.CalendarEventObjectType, repository.PermissionLevelDelete),
		deleteCalendarEvent,
	)
}
