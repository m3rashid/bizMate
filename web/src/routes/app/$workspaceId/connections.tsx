import { ConnectionsView } from '@/components/apps/agents/connectionsView';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/connections')({
	component: ConnectionsPage,
	head: () => metadataToHead(createDefaultMeta('Connections', 'External agents connected to this workspace')),
});

function ConnectionsPage() {
	const { workspaceId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId}>
			<ConnectionsView workspaceId={workspaceId} />
		</PageContainer>
	);
}
