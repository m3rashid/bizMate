'use client';

import { AddEditRole } from '../../components/addEditRole';
import { useGetRoleByRoleIdQuery } from '@/api/permissions/client';
import { PageLoader } from '@/components/lib/loaders';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { useTranslation } from 'react-i18next';

export function EditRoleComponent(props: { workspaceId: string; roleId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const { data, isLoading } = useGetRoleByRoleIdQuery(props.workspaceId, props.roleId);

	if (!hasPermission('role', PERMISSION_UPDATE)) return <UnAuthorizedPage />;
	if (isLoading || !data) return <PageLoader />;
	return (
		<>
			<div className='mb-8'>
				<h1 className='text-2xl font-semibold leading-6 text-gray-900'>{t('Edit Role ({{name}})', { name: data.data.name })}</h1>
				<p className='mt-2 text-sm text-gray-700'>{t('Update this role for this workspace')}</p>
			</div>

			<AddEditRole workspaceId={props.workspaceId} role={data.data} />
		</>
	);
}
