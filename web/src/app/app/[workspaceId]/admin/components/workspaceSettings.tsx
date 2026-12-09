'use client';

import {
	useDeleteWorkspaceMutation,
	useGetWorkspaceListQuery,
	useLeaveWorkspaceMutation,
	useTransferWorkspaceOwnershipMutation,
	useUpdateWorkspaceMutation,
} from '@/api/workspaces/client';
import { apiClient } from '@/api/config';
import { queryKeys } from '@/api/queryKeys';
import { AlertDialog } from '@/components/lib/alertDialog';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { ApiResponse, PaginationResponse, User } from '@/utils/types';
import { useQuery } from '@tanstack/react-query';
import { useRouter } from 'next/navigation';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

export function WorkspaceSettingsTab(props: { workspaceId: string; currentUserId: string }) {
	const { t } = useTranslation();
	const router = useRouter();
	const { hasPermission } = usePermission();
	const { data } = useGetWorkspaceListQuery();
	const workspace = data?.data.find((item) => item.id === props.workspaceId);

	const { data: members } = useQuery({
		queryKey: [queryKeys.users, props.workspaceId],
		queryFn: () => apiClient<ApiResponse<PaginationResponse<User>>>(`/auth/${props.workspaceId}/users/all?page=1&limit=100`),
	});

	const [newOwnerId, setNewOwnerId] = useState('');
	const updateWorkspace = useUpdateWorkspaceMutation(props.workspaceId);
	const deleteWorkspace = useDeleteWorkspaceMutation(props.workspaceId, { onSuccess: () => router.push('/app') });
	const transferOwnership = useTransferWorkspaceOwnershipMutation(props.workspaceId);
	const leaveWorkspace = useLeaveWorkspaceMutation(props.workspaceId, { onSuccess: () => router.push('/app') });

	if (!workspace) return null;

	const isOwner = workspace.created_by_id === props.currentUserId;
	const canUpdate = hasPermission('workspace', PERMISSION_UPDATE);
	const otherMembers = (members?.data.docs ?? []).filter((member) => member.id !== props.currentUserId);

	function handleUpdate(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.currentTarget).entries()) as Record<string, string>;
		updateWorkspace.mutate({ name: formData.name, color: formData.color, description: formData.description ?? '' });
	}

	return (
		<div className='flex max-w-2xl flex-col gap-10 p-2 sm:p-4'>
			<form className='flex flex-col gap-4' onSubmit={handleUpdate}>
				<div>
					<h2 className='text-lg font-semibold'>{t('Workspace settings')}</h2>
					<p className='text-sm text-disabled'>{t('Rename, recolor or describe this workspace')}</p>
				</div>
				<Input name='name' label={t('Name')} defaultValue={workspace.name} required minLength={3} maxLength={50} />
				<Input name='color' type='color' label={t('Color')} defaultValue={workspace.color || '#f48a8a'} required />
				<TextAreaInput name='description' label={t('Description')} defaultValue={workspace.description} maxLength={500} />
				<Button type='submit' className='self-start' disabled={!canUpdate} label={t('Save changes')} />
			</form>

			<div className='flex flex-col gap-4 rounded-lg p-4 ring-2 ring-danger/30'>
				<div>
					<h2 className='text-lg font-semibold'>{t('Membership')}</h2>
					<p className='text-sm text-disabled'>
						{isOwner ? t('You own this workspace. Transfer ownership or delete it.') : t('You can leave this workspace at any time.')}
					</p>
				</div>

				{isOwner ? (
					<>
						<div className='flex flex-col gap-2'>
							<SingleSelectInput
								name='userId'
								label={t('New owner')}
								options={otherMembers.map((member) => ({ label: member.name || member.email, value: member.id }))}
								onChange={setNewOwnerId}
							/>
							<AlertDialog
								title={t('Transfer ownership')}
								description={t('You will no longer be the owner of this workspace. The new owner must already be a member.')}
								confirmLabel={t('Transfer')}
								confirmAction={() => transferOwnership.mutate({ userId: newOwnerId })}
							>
								<Button variant='simple' className='self-start' disabled={!newOwnerId} label={t('Transfer ownership')} />
							</AlertDialog>
						</div>

						<AlertDialog
							title={t('Delete workspace')}
							description={t('This deletes the workspace for every member. This action cannot be undone.')}
							confirmLabel={t('Delete')}
							confirmAction={() => deleteWorkspace.mutate()}
						>
							<Button variant='danger' className='self-start' label={t('Delete workspace')} />
						</AlertDialog>
					</>
				) : (
					<AlertDialog
						title={t('Leave workspace')}
						description={t('You will lose access to this workspace until you are invited again.')}
						confirmLabel={t('Leave')}
						confirmAction={() => leaveWorkspace.mutate()}
					>
						<Button variant='danger' className='self-start' label={t('Leave workspace')} />
					</AlertDialog>
				)}
			</div>
		</div>
	);
}
