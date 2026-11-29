import { HrTabs } from './components/hrTabs';
import { getSessionCookie, getUserFromCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { prefetchUserPermissions } from '@/api/permissions/server';
import { PageContainer } from '@/components/pageContainer';
import { NextjsPageProps } from '@/utils/types';

export default async function HumanResources(props: NextjsPageProps<{ workspaceId: string }>) {
	const params = await props.params;
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();
	const user = await getUserFromCookie();
	await prefetchUserPermissions(queryClient, sessionCookie, params.workspaceId);

	return (
		<PageContainer workspaceId={params.workspaceId}>
			<HrTabs currentUserId={user!.userId} workspaceId={params.workspaceId} />
		</PageContainer>
	);
}
