package calendar

import (
	"net/http"

	"bizMate/internal/api/permissions"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	// /ics and /feed share the calendar read permission: they expose what month/week/day return; viewers hold read, not export
	httpx.Route(mux, "GET "+initialRoute+"/month", httpx.Handler(getCalendarEventsByMonth),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET /api/calendar/feed/{token}", httpx.Handler(getCalendarFeed))

	httpx.Route(mux, "GET "+initialRoute+"/ics", httpx.Handler(exportCalendarICS),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET "+initialRoute+"/feed", httpx.Handler(getCalendarFeedToken),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/import",
		httpx.Handler(importCalendarICS),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(mux, "GET "+initialRoute+"/week", httpx.Handler(getCalendarEventsByWeek),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET "+initialRoute+"/day", httpx.Handler(getCalendarEventsByDay),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/find-time",
		httpx.Handler(findCalendarTime),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET "+initialRoute+"/single/{eventId}", httpx.Handler(getSingleCalendarEventById),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/invite/respond",
		httpx.Handler(respondToCalendarInvite),
		authn.CheckAuthWithWorkspace,
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/create",
		httpx.Handler(createCalendarEvent),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/update",
		httpx.Handler(updateCalendarEvent),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/delete/{eventId}",
		httpx.Handler(deleteCalendarEvent),
		authn.CheckAuthWithWorkspace,
		permissions.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelDelete),
	)
}
