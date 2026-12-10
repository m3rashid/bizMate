import { serverApiClient } from '../serverConfig';
import { queryKeys } from '../queryKeys';
import { CalendarParams, getCalendarUrlQuery } from '@/hooks/calendarHelpers';
import { QueryClient } from '@tanstack/react-query';

function requestUrl(workspaceId: string, params: CalendarParams) {
	const urlQuery = getCalendarUrlQuery(params);
	// the agenda lists the month range; there is no /agenda API route
	const apiView = params.view === 'agenda' ? 'month' : params.view;
	return `/${workspaceId}/calendar/${apiView}?${urlQuery}`;
}

export function getCalendarEvents(workspaceId: string, sessionCookie: string, params: CalendarParams) {
	return () => serverApiClient(requestUrl(workspaceId, params), { headers: { Authorization: sessionCookie } });
}

export async function prefetchCalendarEvents(queryClient: QueryClient, workspaceId: string, sessionCookie: string, params: CalendarParams) {
	return queryClient.prefetchQuery({
		queryKey: [queryKeys.calendarEvents, workspaceId, params.view, getCalendarUrlQuery(params)],
		queryFn: getCalendarEvents(workspaceId, sessionCookie, params),
	});
}
