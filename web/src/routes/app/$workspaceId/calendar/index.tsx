import { currentUserQuery } from '@/api/session';
import { CalendarPossibleQueryParams } from '@/hooks/calendarHelpers';
import { createFileRoute, redirect } from '@tanstack/react-router';

// keep the view/date a shared link carried, then land on the user's own calendar
export const Route = createFileRoute('/app/$workspaceId/calendar/')({
	beforeLoad: async ({ context, params, search }) => {
		const user = await context.queryClient.ensureQueryData(currentUserQuery);
		const query = new URLSearchParams();
		const calendarSearch = search as CalendarPossibleQueryParams;
		for (const key of ['view', 'year', 'month', 'day'] as const) {
			const value = calendarSearch[key];
			if (value !== undefined && value !== '') query.set(key, String(value));
		}
		const suffix = query.size > 0 ? `?${query.toString()}` : '';
		throw redirect({ href: `/app/${params.workspaceId}/calendar/${user.data.id}${suffix}` });
	},
});
