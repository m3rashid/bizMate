import { EditRoleComponent } from '../components/editRole';
import { getSessionCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { getUserPermissionsOnServer, prefetchRoleById } from '@/api/permissions/server';
import { UnAuthorizedPage, PageNotFound } from '@/components/lib/notFound';
import { PageContainer } from '@/components/pageContainer';
import { checkPermission } from '@/hooks/checkPermission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';

export default async function EditRole(props: NextjsPageProps<{ workspaceId: string; roleId: string }>) {
	const params = await props.params;
	if (!isUuid(params.roleId)) return <PageNotFound />;
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();

	const permissions = await getUserPermissionsOnServer(queryClient, params.workspaceId, sessionCookie);
	if (!permissions || permissions.data.length === 0) return <UnAuthorizedPage />;
	if (!checkPermission(permissions.data, { object_type: 'role', level: PERMISSION_UPDATE })) return <UnAuthorizedPage />;

	await prefetchRoleById(queryClient, params.workspaceId, params.roleId, sessionCookie);

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer workspaceId={params.workspaceId} bodyClassName='flex flex-col'>
				<EditRoleComponent workspaceId={params.workspaceId} roleId={params.roleId} />
			</PageContainer>
		</HydrationBoundary>
	);
}

export const metadata: Metadata = createDefaultMeta('Edit Role', "Update this role's permissions");
