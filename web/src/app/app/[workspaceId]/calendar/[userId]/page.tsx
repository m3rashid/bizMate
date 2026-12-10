import { getSessionCookie, getUserFromCookie } from '@/actions/auth';
import { prefetchCalendarEvents } from '@/api/calendar/server';
import { getQueryClientForServer } from '@/api/config';
import { Calendar } from '@/components/apps/calendar';
import { PageNotFound } from '@/components/lib/notFound';
import { PageContainer } from '@/components/pageContainer';
import { CalendarPossibleQueryParams, getCalendarParams } from '@/hooks/calendarHelpers';
import { isUuid } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';

export default async function CalendarPage(props: NextjsPageProps<{ workspaceId: string; userId: string }, CalendarPossibleQueryParams>) {
	const params = await props.params;
	if (!isUuid(params.userId)) return <PageNotFound />;
	const sessionCookie = await getSessionCookie();
	if (!sessionCookie) return null;
	const user = await getUserFromCookie();
	if (!user) return null;

	const queryClient = getQueryClientForServer();
	const calendarParams = getCalendarParams(await props.searchParams);

	await prefetchCalendarEvents(queryClient, params.workspaceId, sessionCookie, calendarParams);

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer workspaceId={params.workspaceId} bodyClassName='overflow-hidden p-0 sm:p-0'>
				<Calendar {...calendarParams} currentUserId={user.userId} />
			</PageContainer>
		</HydrationBoundary>
	);
}
