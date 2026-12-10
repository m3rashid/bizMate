import { getSessionCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { perfetchSingleFormById } from '@/api/forms/server';
import { getUserPermissionsOnServer } from '@/api/permissions/server';
import { FormDesignerComponent } from '@/components/apps/forms/designer';
import { FormNav } from '@/components/apps/forms/formNav';
import { PageNotFound, UnAuthorizedPage } from '@/components/lib/notFound';
import { PageContainer } from '@/components/pageContainer';
import { checkPermission } from '@/hooks/checkPermission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';

export default async function FormDesigner(props: NextjsPageProps<{ workspaceId: string; formId: string }>) {
	const params = await props.params;
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();
	if (!isUuid(params.formId)) return <PageNotFound />;

	const permissions = await getUserPermissionsOnServer(queryClient, params.workspaceId, sessionCookie);
	if (!permissions || permissions.data.length === 0) return <UnAuthorizedPage />;
	if (!checkPermission(permissions.data, { object_type: 'form', level: PERMISSION_UPDATE })) return <UnAuthorizedPage />;

	if (!(await perfetchSingleFormById(queryClient, params.workspaceId, params.formId, sessionCookie))) return <PageNotFound />;

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer workspaceId={params.workspaceId} bodyClassName='p-0 sm:p-0'>
				<div className='flex h-full flex-col'>
					<FormNav workspaceId={params.workspaceId} formId={params.formId} active='designer' className='px-3 pt-3' />
					<div className='min-h-0 flex-1'>
						<FormDesignerComponent formId={params.formId} workspaceId={params.workspaceId} />
					</div>
				</div>
			</PageContainer>
		</HydrationBoundary>
	);
}

export const metadata: Metadata = createDefaultMeta('Design forms');
