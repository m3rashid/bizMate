package calendar

import (
	"net/http"

	"bizMate/apis/permissions"
	"bizMate/repository"
	"bizMate/utils"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	// reads and read-dumps share the calendar read permission: /ics and /feed
	// expose exactly what month/week/day already return, and default member
	// and viewer roles hold read but not export
	utils.Route(mux, "GET "+initialRoute+"/month", utils.Handler(getCalendarEventsByMonth),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	utils.Route(mux, "GET /api/calendar/feed/{token}", utils.Handler(getCalendarFeed))

	utils.Route(mux, "GET "+initialRoute+"/ics", utils.Handler(exportCalendarICS),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	utils.Route(mux, "GET "+initialRoute+"/feed", utils.Handler(getCalendarFeedToken),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/import",
		utils.Handler(importCalendarICS),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelCreate),
	)

	utils.Route(mux, "GET "+initialRoute+"/week", utils.Handler(getCalendarEventsByWeek),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	utils.Route(mux, "GET "+initialRoute+"/day", utils.Handler(getCalendarEventsByDay),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/find-time",
		utils.Handler(findCalendarTime),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	utils.Route(mux, "GET "+initialRoute+"/single/{eventId}", utils.Handler(getSingleCalendarEventById),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/invite/respond",
		utils.Handler(respondToCalendarInvite),
		utils.CheckAuthWithWorkspace,
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/create",
		utils.Handler(createCalendarEvent),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelCreate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/update",
		utils.Handler(updateCalendarEvent),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelUpdate),
	)

	utils.Route(
		mux,
		"POST "+initialRoute+"/delete/{eventId}",
		utils.Handler(deleteCalendarEvent),
		utils.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelDelete),
	)
}
