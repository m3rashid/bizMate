import { ListWorkflows } from '@/components/apps/workflows';
import { getSessionCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { prefetchUserPermissions } from '@/api/permissions/server';
import { PageContainer } from '@/components/pageContainer';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';

export default async function WorkflowsPage(props: NextjsPageProps<{ workspaceId: string }>) {
	const params = await props.params;
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();
	await prefetchUserPermissions(queryClient, sessionCookie, params.workspaceId);

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer workspaceId={params.workspaceId}>
				<ListWorkflows workspaceId={params.workspaceId} />
			</PageContainer>
		</HydrationBoundary>
	);
}

export const metadata: Metadata = createDefaultMeta('Workflows', 'Automate work across your workspace');
