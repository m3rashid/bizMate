import { ProjectsGrid } from '../components/projectsGrid';
import { WorkspaceDashboard } from '../components/workspaceDashboard';
import { getSessionCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { prefetchWorkspaceDashboardData } from '@/api/dashboard/server';
import { prefetchUserPermissions } from '@/api/permissions/server';
import { PageContainer } from '@/components/pageContainer';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';

export default async function WorkspaceHome(props: NextjsPageProps<{ workspaceId: string }>) {
	const params = await props.params;
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();
	await prefetchUserPermissions(queryClient, sessionCookie, params.workspaceId);
	await prefetchWorkspaceDashboardData(queryClient, sessionCookie, params.workspaceId);

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer workspaceId={params.workspaceId}>
				<WorkspaceDashboard workspaceId={params.workspaceId} />
				<ProjectsGrid workspaceId={params.workspaceId} />
			</PageContainer>
		</HydrationBoundary>
	);
}

export const metadata: Metadata = createDefaultMeta('Your Bizmate Workspace');
