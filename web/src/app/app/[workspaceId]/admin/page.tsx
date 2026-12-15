import { AdminTabs } from './components';
import { getSessionCookie, getUserFromCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { prefetchUserPermissions } from '@/api/permissions/server';
import { PageContainer } from '@/components/pageContainer';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';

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
