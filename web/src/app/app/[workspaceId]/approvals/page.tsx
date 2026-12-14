import { ApprovalInbox } from '@/components/apps/agents/approvalInbox';
import { PageContainer } from '@/components/pageContainer';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { Metadata } from 'next';

export default async function ApprovalsPage(props: NextjsPageProps<{ workspaceId: string }>) {
	const params = await props.params;

	return (
		<PageContainer workspaceId={params.workspaceId}>
			<ApprovalInbox workspaceId={params.workspaceId} />
		</PageContainer>
	);
}

export const metadata: Metadata = createDefaultMeta('Approvals', 'Review what your agents want to do');
