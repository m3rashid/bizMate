import { ApprovalInbox } from '@/components/apps/agents/approvalInbox';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/approvals')({
	component: ApprovalsPage,
	head: () => metadataToHead(createDefaultMeta('Approvals', 'Review what your agents want to do')),
});

function ApprovalsPage() {
	const { workspaceId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId}>
			<ApprovalInbox workspaceId={workspaceId} />
		</PageContainer>
	);
}
