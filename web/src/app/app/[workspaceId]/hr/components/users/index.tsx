'use client';

import { UserDetailDrawer } from './userDetailTabs';
import { queryKeys } from '@/api/queryKeys';
import { CardList } from '@/components/lib/cardList';
import { CardActions } from '@/components/lib/cardActions';
import { EmptyState } from '@/components/lib/emptyState';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ } from '@/utils/constants';
import { cn } from '@/utils/helpers';
import { User } from '@/utils/types';
import CalendarDaysIcon from '@heroicons/react/24/outline/CalendarDaysIcon';
import InformationCircleIcon from '@heroicons/react/24/outline/InformationCircleIcon';
import { useRouter } from 'next/navigation';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

function UserCard({ workspaceId, onShowDetail, ...user }: User & { workspaceId: string; onShowDetail: () => void }) {
	const { t } = useTranslation();
	const router = useRouter();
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

			<CardActions
				actions={[
					{
						label: t('View {{name}} details', { name: user.name }),
						icon: <InformationCircleIcon className='h-8 w-8 p-1.5' />,
						onClick: onShowDetail,
					},
					{
						label: t('View {{name}} calendar', { name: user.name }),
						icon: <CalendarDaysIcon className='h-8 w-8 p-1.5' />,
						onClick: () => router.push(`/app/${workspaceId}/calendar/${user.id}`),
					},
				]}
			/>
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
				title={t('Members')}
				paginateUrl={`/auth/${props.workspaceId}/users/all`}
				queryKeys={[queryKeys.users]}
				workspaceId={props.workspaceId}
				defaultEmptyStateName='users'
				emptyState={<EmptyState title={t('No members yet')} description={t('Invite someone from Workspace Invitations')} />}
				description={t('Manage members in this workspace')}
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
