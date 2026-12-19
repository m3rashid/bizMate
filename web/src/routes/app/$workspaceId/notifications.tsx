import { NotificationsCenter } from '@/components/apps/notifications';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/notifications')({
	component: NotificationsPage,
	head: () => metadataToHead(createDefaultMeta('Notifications', 'Everything that happened while you were away')),
});

function NotificationsPage() {
	const { workspaceId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId}>
			<NotificationsCenter workspaceId={workspaceId} />
		</PageContainer>
	);
}
