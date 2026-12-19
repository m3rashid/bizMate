import { ListWorkflows } from '@/components/apps/workflows';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/workflows/')({
	component: WorkflowsPage,
	head: () => metadataToHead(createDefaultMeta('Workflows', 'Automate work across your workspace')),
});

function WorkflowsPage() {
	const { workspaceId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId}>
			<ListWorkflows workspaceId={workspaceId} />
		</PageContainer>
	);
}
