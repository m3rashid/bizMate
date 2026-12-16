'use client';

import { UserDetailDrawer } from './userDetailTabs';
import { queryKeys } from '@/api/queryKeys';
import { CardList } from '@/components/lib/cardList';
import { CardActions } from '@/components/lib/cardActions';
import { Chip } from '@/components/lib/chip';
import { EmptyState } from '@/components/lib/emptyState';
import { Input } from '@/components/lib/input';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_CREATE, PERMISSION_EXPORT, PERMISSION_READ } from '@/utils/constants';
import { cn } from '@/utils/helpers';
import { User } from '@/utils/types';
import CalendarDaysIcon from '@heroicons/react/24/outline/CalendarDaysIcon';
import InformationCircleIcon from '@heroicons/react/24/outline/InformationCircleIcon';
import { useRouter } from 'next/navigation';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

function UserCard({ workspaceId, onShowDetail, ...user }: User & { workspaceId: string; onShowDetail: () => void }) {
	const { t } = useTranslation();
	const router = useRouter();
	return (
		<div className='hover:ring-primary relative h-min rounded-lg p-2.5 shadow-xs ring-1 ring-gray-100 select-none'>
			<div>
				<div className='flex items-center gap-2'>
					<button
						type='button'
						onClick={onShowDetail}
						className={cn(
							'block cursor-pointer text-start font-semibold hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
							user.deactivated ? 'text-danger' : 'text-gray-800'
						)}
					>
						{user.name}
					</button>
					{user.role_name ? (
						<Chip size='small' variant='primary'>
							{user.role_name}
						</Chip>
					) : null}
				</div>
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
	const canExport = hasPermission('user', PERMISSION_EXPORT);
	const canInvite = hasPermission('workspace_invite', PERMISSION_CREATE);
	const [detailRow, setDetailRow] = useState<User | undefined>(undefined);
	const [searchInput, setSearchInput] = useState('');
	const [search, setSearch] = useState('');

	// typing must not fire a request per keystroke
	useEffect(() => {
		const timer = setTimeout(() => setSearch(searchInput.trim()), 300);
		return () => clearTimeout(timer);
	}, [searchInput]);

	if (!hasPermission('user', PERMISSION_READ)) return <UnAuthorizedPage />;
	return (
		<>
			<UserDetailDrawer workspaceId={props.workspaceId} open={!!detailRow} onClose={() => setDetailRow(undefined)} {...detailRow!} />

			<div className='mb-3 w-full sm:w-64'>
				<Input name='search' placeholder={t('Search members')} value={searchInput} onChange={(e) => setSearchInput(e.target.value)} />
			</div>

			<CardList<User>
				title={t('Members')}
				paginateUrl={`/auth/${props.workspaceId}/users/all`}
				queryKeys={[queryKeys.users]}
				queryParams={{ search: search || undefined }}
				workspaceId={props.workspaceId}
				defaultEmptyStateName='users'
				emptyState={<EmptyState title={t('No members yet')} description={t('Invite someone from Workspace Invitations')} />}
				description={t('Manage members in this workspace')}
				tableExportprops={canExport ? { tableName: 'user_table', workspaceId: props.workspaceId } : undefined}
				{...(canInvite ? { addButtonLink: `/app/${props.workspaceId}/hr?tab=invitations`, addButtonProps: { label: t('Invite members') } } : {})}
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
