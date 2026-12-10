'use client';

import { UserDetailDrawer } from './userDetailTabs';
import { queryKeys } from '@/api/queryKeys';
import { CardList } from '@/components/lib/cardList';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { Tooltip } from '@/components/lib/tooltip';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ } from '@/utils/constants';
import { cn } from '@/utils/helpers';
import { User } from '@/utils/types';
import InformationCircleIcon from '@heroicons/react/24/outline/InformationCircleIcon';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

function UserCard({ workspaceId, onShowDetail, ...user }: User & { workspaceId: string; onShowDetail: () => void }) {
	const { t } = useTranslation();
	return (
		<div className='relative h-min select-none rounded-lg p-2.5 shadow-lg ring-2 ring-gray-100 hover:ring-primary'>
			<div>
				<button
					type='button'
					onClick={onShowDetail}
					className={cn(
						'block w-full cursor-pointer text-left font-semibold hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
						user.deactivated ? 'text-danger' : 'text-gray-800'
					)}
				>
					{user.name}
				</button>
				<p className='text-sm text-gray-500'>{user.email}</p>
				{user.phone && user.phone.split(' ')[1] ? <p className='text-sm text-gray-500'>{user.phone}</p> : null}
			</div>

			<div className='absolute right-1 top-1'>
				<Tooltip label={t('User details')} position='left'>
					<button
						type='button'
						onClick={onShowDetail}
						aria-label={t('View {{name}} details', { name: user.name })}
						className='flex h-8 w-8 items-center justify-center rounded-md text-disabled hover:bg-primaryLight focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'
					>
						<InformationCircleIcon aria-hidden='true' className='h-5 w-5' />
					</button>
				</Tooltip>
			</div>
		</div>
	);
}

export function Users(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const [detailRow, setDetailRow] = useState<User | undefined>(undefined);

	if (!hasPermission('user', PERMISSION_READ)) return <UnAuthorizedPage />;
	return (
		<>
			<UserDetailDrawer workspaceId={props.workspaceId} open={!!detailRow} onClose={() => setDetailRow(undefined)} {...detailRow!} />

			<CardList<User>
				title={t('Users')}
				paginateUrl={`/auth/${props.workspaceId}/users/all`}
				queryKeys={[queryKeys.users]}
				workspaceId={props.workspaceId}
				defaultEmptyStateName='users'
				description={t('Manage users in this workspace')}
				tableExportprops={{ tableName: 'user_table', workspaceId: props.workspaceId }}
				cardRenderer={(user) => (
					<UserCard
						workspaceId={props.workspaceId}
						{...{
							...user,
							onShowDetail: () => setDetailRow(user),
						}}
					/>
				)}
			/>
		</>
	);
}
