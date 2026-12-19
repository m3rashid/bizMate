import { useCurrentUser } from '@/api/session';
import { AdminTabs } from '@/views/app/[workspaceId]/admin/components';
import { PageLoader } from '@/components/lib/loaders';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/admin')({
	component: AdminPage,
	head: () => metadataToHead(createDefaultMeta('Admin', 'Manage workspace activity, settings and agents')),
});

function AdminPage() {
	const { workspaceId } = Route.useParams();
	const { data } = useCurrentUser();
	if (!data?.data) return <PageLoader />;

	return (
		<PageContainer workspaceId={workspaceId}>
			<AdminTabs currentUserId={data.data.id} workspaceId={workspaceId} />
		</PageContainer>
	);
}
