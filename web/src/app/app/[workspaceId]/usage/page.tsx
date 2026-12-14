import { UsageView } from '@/components/apps/agents/usageView';
import { PageContainer } from '@/components/pageContainer';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { Metadata } from 'next';

export default async function UsagePage(props: NextjsPageProps<{ workspaceId: string }>) {
	const params = await props.params;

	return (
		<PageContainer workspaceId={params.workspaceId}>
			<UsageView workspaceId={params.workspaceId} />
		</PageContainer>
	);
}

export const metadata: Metadata = createDefaultMeta('Usage', 'Agent credit usage');
