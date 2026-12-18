import { useCurrentUser } from '@/api/session';
import { Calendar } from '@/components/apps/calendar';
import { PageLoader } from '@/components/lib/loaders';
import { PageNotFound } from '@/components/lib/notFound';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { CalendarPossibleQueryParams, getCalendarParams } from '@/hooks/calendarHelpers';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { createFileRoute, useSearch } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/calendar/$userId')({
	component: CalendarPage,
	head: () => metadataToHead(createDefaultMeta('Calendar', 'Manage your workspace calendar')),
});

function CalendarPage() {
	const { workspaceId, userId } = Route.useParams();
	const search = useSearch({ strict: false }) as CalendarPossibleQueryParams;
	const { data } = useCurrentUser();

	if (!isUuid(userId)) return <PageNotFound />;
	if (!data?.data) return <PageLoader />;

	return (
		<PageContainer workspaceId={workspaceId} bodyClassName='overflow-hidden p-0 @vsm:p-0'>
			<Calendar {...getCalendarParams(search)} currentUserId={data.data.id} />
		</PageContainer>
	);
}
