import { getSessionCookie, getUserFromCookie } from '@/actions/auth';
import { Calendar } from '@/components/apps/calendar';
import { PageNotFound } from '@/components/lib/notFound';
import { PageContainer } from '@/components/pageContainer';
import { CalendarPossibleQueryParams, getCalendarParams } from '@/hooks/calendarHelpers';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { Metadata } from 'next';

export default async function CalendarPage(props: NextjsPageProps<{ workspaceId: string; userId: string }, CalendarPossibleQueryParams>) {
	const params = await props.params;
	if (!isUuid(params.userId)) return <PageNotFound />;
	const sessionCookie = await getSessionCookie();
	if (!sessionCookie) return null;
	const user = await getUserFromCookie();
	if (!user) return null;

	const calendarParams = getCalendarParams(await props.searchParams);

	// no server prefetch: the events query sets refetchOnMount 'always', so
	// anything dehydrated here is discarded and fetched again on mount
	return (
		<PageContainer workspaceId={params.workspaceId} bodyClassName='overflow-hidden p-0 sm:p-0'>
			<Calendar {...calendarParams} currentUserId={user.userId} />
		</PageContainer>
	);
}

export const metadata: Metadata = createDefaultMeta('Calendar', 'Manage your workspace calendar');
