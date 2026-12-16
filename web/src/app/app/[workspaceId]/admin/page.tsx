import { AdminTabs } from './components';
import { getSessionCookie, getUserFromCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { prefetchUserPermissions } from '@/api/permissions/server';
import { PageContainer } from '@/components/pageContainer';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';

export default async function HumanResources(props: NextjsPageProps<{ workspaceId: string }>) {
	const params = await props.params;
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();
	const user = await getUserFromCookie();
	if (!user) return null;
	await prefetchUserPermissions(queryClient, sessionCookie, params.workspaceId);

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer workspaceId={params.workspaceId}>
				<AdminTabs currentUserId={user.userId} workspaceId={params.workspaceId} />
			</PageContainer>
		</HydrationBoundary>
	);
}

export const metadata: Metadata = createDefaultMeta('Admin', 'Manage workspace activity, settings and agents');
