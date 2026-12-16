import { getSessionCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { perfetchSingleFormById } from '@/api/forms/server';
import { getUserPermissionsOnServer } from '@/api/permissions/server';
import { FormNav } from '@/components/apps/forms/formNav';
import { FormResponsesTable } from '@/components/apps/forms/designer/formResponse';
import { PageNotFound, UnAuthorizedPage } from '@/components/lib/notFound';
import { PageContainer } from '@/components/pageContainer';
import { checkPermission } from '@/hooks/checkPermission';
import { PERMISSION_READ } from '@/utils/constants';
import { isObjectId, isUuid, createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';

export default async function FormResponses(props: NextjsPageProps<{ workspaceId: string; formId: string }, { response?: string }>) {
	const params = await props.params;
	const searchParams = await props.searchParams;
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();

	if (!isUuid(params.formId)) return <PageNotFound />;

	const permissions = await getUserPermissionsOnServer(queryClient, params.workspaceId, sessionCookie);

	if (!permissions || permissions.data.length === 0) return <UnAuthorizedPage />;
	if (!checkPermission(permissions.data, { object_type: 'form_responses', level: PERMISSION_READ })) return <UnAuthorizedPage />;

	if (!(await perfetchSingleFormById(queryClient, params.workspaceId, params.formId, sessionCookie))) return <PageNotFound />;

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer workspaceId={params.workspaceId}>
				<FormNav workspaceId={params.workspaceId} formId={params.formId} active='responses' className='mb-4' />
				<FormResponsesTable
					formId={params.formId}
					workspaceId={params.workspaceId}
					initialResponseId={isUuid(searchParams.response ?? '') || isObjectId(searchParams.response) ? searchParams.response : undefined}
				/>
			</PageContainer>
		</HydrationBoundary>
	);
}

export const metadata: Metadata = createDefaultMeta('Form Responses', 'Read and review submitted responses');
