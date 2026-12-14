import { ConnectionsView } from '@/components/apps/agents/connectionsView';
import { PageContainer } from '@/components/pageContainer';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { Metadata } from 'next';

export default async function ConnectionsPage(props: NextjsPageProps<{ workspaceId: string }>) {
	const params = await props.params;

	return (
		<PageContainer workspaceId={params.workspaceId}>
			<ConnectionsView workspaceId={params.workspaceId} />
		</PageContainer>
	);
}

export const metadata: Metadata = createDefaultMeta('Connections', 'External agents connected to this workspace');
