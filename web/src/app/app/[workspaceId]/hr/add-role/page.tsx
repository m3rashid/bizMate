import { AddEditRole } from '../components/addEditRole';
import { getSessionCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { getUserPermissionsOnServer } from '@/api/permissions/server';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { PageContainer } from '@/components/pageContainer';
import { TranslatedText } from '@/translations/translatedText';
import { checkPermission } from '@/hooks/checkPermission';
import { PERMISSION_CREATE } from '@/utils/constants';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';

export default async function AddRole(props: NextjsPageProps<{ workspaceId: string }>) {
	const params = await props.params;
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();

	const permissions = await getUserPermissionsOnServer(queryClient, params.workspaceId, sessionCookie);
	if (!permissions || permissions.data.length === 0) return <UnAuthorizedPage />;
	if (!checkPermission(permissions.data, { object_type: 'role', level: PERMISSION_CREATE })) return <UnAuthorizedPage />;

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer workspaceId={params.workspaceId} bodyClassName='flex flex-col'>
				<div className='mb-8'>
					<h1 className='text-2xl leading-6 font-semibold text-gray-900'>
						<TranslatedText text='Add Role' />
					</h1>
					<p className='mt-2 text-sm text-gray-700'>
						<TranslatedText text='Add a new role for this workspace' />
					</p>
				</div>

				<AddEditRole workspaceId={params.workspaceId} />
			</PageContainer>
		</HydrationBoundary>
	);
}

export const metadata: Metadata = createDefaultMeta('Add Role', 'Add a new role for this workspace');
