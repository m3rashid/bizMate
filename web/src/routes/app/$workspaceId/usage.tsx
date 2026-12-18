import { UsageView } from '@/components/apps/agents/usageView';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/usage')({
	component: UsagePage,
	head: () => metadataToHead(createDefaultMeta('Usage', 'Agent credit usage')),
});

function UsagePage() {
	const { workspaceId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId}>
			<UsageView workspaceId={workspaceId} />
		</PageContainer>
	);
}
