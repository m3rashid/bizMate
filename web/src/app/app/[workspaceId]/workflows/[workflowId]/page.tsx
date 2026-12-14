import { WorkflowEditor } from '@/components/apps/workflows/editor';
import { getSessionCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { getUserPermissionsOnServer } from '@/api/permissions/server';
import { PageNotFound, UnAuthorizedPage } from '@/components/lib/notFound';
import { PageContainer } from '@/components/pageContainer';
import { checkPermission } from '@/hooks/checkPermission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';

export default async function EditWorkflow(props: NextjsPageProps<{ workspaceId: string; workflowId: string }>) {
	const params = await props.params;
	if (!isUuid(params.workflowId)) return <PageNotFound />;

	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();

	const permissions = await getUserPermissionsOnServer(queryClient, params.workspaceId, sessionCookie);
	if (!permissions || permissions.data.length === 0) return <UnAuthorizedPage />;
	if (!checkPermission(permissions.data, { object_type: 'workflow', level: PERMISSION_UPDATE })) return <UnAuthorizedPage />;

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer workspaceId={params.workspaceId}>
				<WorkflowEditor workspaceId={params.workspaceId} workflowId={params.workflowId} />
			</PageContainer>
		</HydrationBoundary>
	);
}

export const metadata: Metadata = createDefaultMeta('Edit workflow', 'Edit a workflow');
