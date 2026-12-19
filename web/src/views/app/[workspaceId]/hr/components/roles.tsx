import { useNavigate } from '@tanstack/react-router';

import { queryKeys } from '@/api/queryKeys';
import { CardList } from '@/components/lib/cardList';
import { CardActions } from '@/components/lib/cardActions';
import { Chip } from '@/components/lib/chip';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ, permissionLevelLabels } from '@/utils/constants';
import { Role } from '@/utils/types';
import PencilSquareIcon from '@heroicons/react/24/outline/PencilSquareIcon';
import { useTranslation } from 'react-i18next';

function RoleCard({ ...role }: Role & { onEdit: () => void }) {
	const { t } = useTranslation();
	return (
		<div className='hover:ring-primary relative h-min rounded-lg p-2.5 shadow-xs ring-1 ring-gray-100 select-none'>
			<CardActions actions={[{ label: t('Edit role'), icon: <PencilSquareIcon className='h-8 w-8 p-1.5' />, onClick: role.onEdit }]} />
			<div>
				<p className='font-semibold text-gray-800'>{role.display_name ?? role.name}</p>
				<p className='text-sm text-gray-500'>{role.display_description ?? role.description}</p>
			</div>

			<div className='mt-2 flex flex-wrap items-center gap-2'>
				{role.permissions.map((perm, index) => (
					<Chip className='bg-primaryLight text-gray-600' size='small' key={index}>
						{t(perm.object_type)} :{' '}
						{permissionLevelLabels(perm.level)
							.map((label) => t(label))
							.join(', ')}
					</Chip>
				))}
			</div>
		</div>
	);
}

export function Roles(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const { hasPermission } = usePermission();

	if (!hasPermission('role', PERMISSION_READ)) return <UnAuthorizedPage />;
	return (
		<CardList<Role>
			title={t('Roles')}
			paginateUrl={`/${props.workspaceId}/permissions/roles/all`}
			queryKeys={[queryKeys.roles]}
			workspaceId={props.workspaceId}
			defaultEmptyStateName='roles'
			addButtonLink={`/app/${props.workspaceId}/hr/add-role`}
			addButtonProps={{ label: t('New role') }}
			description={t('Manage all roles')}
			cardRenderer={(role) => <RoleCard onEdit={() => navigate({ href: `/app/${props.workspaceId}/hr/edit-role/${role.id}` })} {...role} />}
		/>
	);
}
