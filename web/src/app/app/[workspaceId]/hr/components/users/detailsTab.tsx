'use client';

import { useGetUserBarePermissions, useRemoveUserFromWorkspace } from '@/api/permissions/client';
import { AlertDialog } from '@/components/lib/alertDialog';
import { Button } from '@/components/lib/button';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_DELETE } from '@/utils/constants';
import { snakeCaseToSentenceCase } from '@/utils/helpers';
import { User } from '@/utils/types';
import { format } from 'date-fns';
import { hi } from 'date-fns/locale';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export function UserDetails(props: { workspaceId: string; user: User }) {
	const { t, i18n } = useTranslation();
	const { hasPermission } = usePermission();
	const { data: barePermissions } = useGetUserBarePermissions(props.workspaceId, props.user.id);
	const { mutate: removeUserFromWorkspace } = useRemoveUserFromWorkspace(props.workspaceId, props.user.id);

	function handleRemoveUserFromWorkspace() {
		if (!hasPermission('user', PERMISSION_DELETE)) {
			toast.error(t('You do not have permission to remove this user'));
			return;
		}
		removeUserFromWorkspace();
	}

	const revokeButtonDisabled =
		!hasPermission('user', PERMISSION_DELETE) ||
		(barePermissions?.data || []).some((permission) => permission.object_type === 'workspace' && permission.level === 64);

	const userDetailLabels: Record<string, string> = {
		id: t('Id'),
		name: t('Name'),
		email: t('Email'),
		phone: t('Phone'),
		avatar: t('Avatar'),
		deactivated: t('Deactivated'),
		provider: t('Provider'),
		role_id: t('Role ID'),
		role_name: t('Role name'),
		created_at: t('Created at'),
	};

	return (
		<div className='px-2 pb-2 sm:px-4 sm:pb-4'>
			<table className='border-spacing-x-8'>
				<tbody>
					{Object.entries(props.user).map(([key, value]) => {
						if (!value) return null;
						return (
							<tr key={key}>
								<td className='py-0.5 pr-2 font-semibold'>{userDetailLabels[key] ?? t(snakeCaseToSentenceCase(key))}</td>
								<td className='py-0.5 pl-2'>
									{key === 'created_at'
										? format(new Date(value as string), 'dd MMM, yyyy - hh:mm aa', { locale: i18n.language === 'hi' ? hi : undefined })
										: value}
								</td>
							</tr>
						);
					})}
				</tbody>
			</table>

			<div className='float-right mt-4'>
				<AlertDialog
					title={t('Are you sure?')}
					confirmAction={handleRemoveUserFromWorkspace}
					description={t('Are you sure you want to remove this user from the workspace?')}
				>
					<Button size='small' variant='danger' disabled={revokeButtonDisabled}>
						{t('Remove user from workspace')}
					</Button>
				</AlertDialog>
			</div>
		</div>
	);
}
