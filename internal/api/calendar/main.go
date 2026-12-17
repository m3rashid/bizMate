package calendar

import (
	"net/http"

	"bizMate/internal/api/authz"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
)

func SetupHTTP(initialRoute string, mux *http.ServeMux) {
	// /ics and /feed share the calendar read permission: they expose what month/week/day return; viewers hold read, not export
	httpx.Route(mux, "GET "+initialRoute+"/month", httpx.Handler(getCalendarEventsByMonth),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET /api/calendar/feed/{token}", httpx.Handler(getCalendarFeed))

	httpx.Route(mux, "GET "+initialRoute+"/ics", httpx.Handler(exportCalendarICS),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET "+initialRoute+"/feed", httpx.Handler(getCalendarFeedToken),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/import",
		httpx.Handler(importCalendarICS),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(mux, "GET "+initialRoute+"/week", httpx.Handler(getCalendarEventsByWeek),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET "+initialRoute+"/day", httpx.Handler(getCalendarEventsByDay),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/find-time",
		httpx.Handler(findCalendarTime),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
	)

	httpx.Route(mux, "GET "+initialRoute+"/single/{eventId}", httpx.Handler(getSingleCalendarEventById),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelRead),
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
		authz.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelCreate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/update",
		httpx.Handler(updateCalendarEvent),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelUpdate),
	)

	httpx.Route(
		mux,
		"POST "+initialRoute+"/delete/{eventId}",
		httpx.Handler(deleteCalendarEvent),
		authn.CheckAuthWithWorkspace,
		authz.CheckPermission(repository.CalendarEventObjectType, repository.PermissionLevelDelete),
	)
}
