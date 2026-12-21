import { useNavigate } from '@tanstack/react-router';

import { apiClient } from '@/api/config';
import { queryKeys } from '@/api/queryKeys';
import {
	useDeleteWorkspaceMutation,
	useGetWorkspaceListQuery,
	useLeaveWorkspaceMutation,
	useTransferWorkspaceOwnershipMutation,
	useUpdateWorkspaceMutation,
} from '@/api/workspaces/client';
import { AlertDialog } from '@/components/lib/alertDialog';
import { Button } from '@/components/lib/button';
import { Card } from '@/components/lib/card';
import { ColorInput } from '@/components/lib/colorInput';
import { Input } from '@/components/lib/input';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { ApiResponse, PaginationResponse, User } from '@/utils/types';
import { useQuery } from '@tanstack/react-query';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

export function WorkspaceSettingsTab(props: { workspaceId: string; currentUserId: string }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const { hasPermission } = usePermission();
	const { data } = useGetWorkspaceListQuery();
	const workspace = data?.data.find((item) => item.id === props.workspaceId);

	const { data: members } = useQuery({
		queryKey: [queryKeys.users, props.workspaceId],
		queryFn: () => apiClient<ApiResponse<PaginationResponse<User>>>(`/auth/${props.workspaceId}/users/all?page=1&limit=100`),
	});

	const [newOwnerId, setNewOwnerId] = useState('');
	const [deletePassword, setDeletePassword] = useState('');
	const updateWorkspace = useUpdateWorkspaceMutation(props.workspaceId);
	const deleteWorkspace = useDeleteWorkspaceMutation(props.workspaceId, { onSuccess: () => navigate({ href: '/app' }) });
	const transferOwnership = useTransferWorkspaceOwnershipMutation(props.workspaceId);
	const leaveWorkspace = useLeaveWorkspaceMutation(props.workspaceId, { onSuccess: () => navigate({ href: '/app' }) });

	if (!workspace) return null;

	const isOwner = workspace.created_by_id === props.currentUserId;
	const canUpdate = hasPermission('workspace', PERMISSION_UPDATE);
	const otherMembers = (members?.data.docs ?? []).filter((member) => member.id !== props.currentUserId);
	const canTransferOwnership = otherMembers.length > 0;

	function handleUpdate(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.currentTarget).entries()) as Record<string, string>;
		updateWorkspace.mutate({ name: formData.name, color: formData.color, description: formData.description ?? '' });
	}

	return (
		<div className='@vsm:p-4 flex max-w-2xl flex-col gap-6 p-2'>
			<Card
				title={t('Workspace settings')}
				description={canUpdate ? t('Rename, recolor or describe this workspace') : t('You do not have permission to update this workspace')}
			>
				{canUpdate ? (
					<form className='flex flex-col gap-4' onSubmit={handleUpdate}>
						<Input name='name' label={t('Name')} defaultValue={workspace.name} required minLength={3} maxLength={50} />
						<ColorInput name='color' label={t('Color')} defaultValue={workspace.color || '#f48a8a'} required />
						<TextAreaInput name='description' label={t('Description')} defaultValue={workspace.description ?? undefined} maxLength={500} />
						<Button size='small' type='submit' className='self-start' label={t('Save changes')} />
					</form>
				) : (
					<dl className='flex flex-col gap-3 text-sm'>
						<div>
							<dt className='text-disabled'>{t('Name')}</dt>
							<dd>{workspace.name}</dd>
						</div>
						<div>
							<dt className='text-disabled'>{t('Color')}</dt>
							<dd className='flex items-center gap-2'>
								<span className='h-4 w-4 rounded border border-black/10' style={{ backgroundColor: workspace.color }} />
								{workspace.color}
							</dd>
						</div>
						<div>
							<dt className='text-disabled'>{t('Description')}</dt>
							<dd>{workspace.description || '-'}</dd>
						</div>
					</dl>
				)}
			</Card>

			{isOwner ? (
				<>
					<Card
						title={t('Transfer ownership')}
						description={t('You will no longer be the owner of this workspace. The new owner must already be a member.')}
						disabled={!canTransferOwnership}
					>
						<SingleSelectInput
							name='userId'
							label={t('New owner')}
							disabled={!canTransferOwnership}
							options={otherMembers.map((member) => ({ label: member.name || member.email, value: member.id }))}
							onChange={setNewOwnerId}
						/>
						<AlertDialog
							title={t('Transfer ownership')}
							description={t('You will no longer be the owner of this workspace. The new owner must already be a member.')}
							confirmLabel={t('Transfer')}
							confirmAction={() => transferOwnership.mutate({ userId: newOwnerId })}
						>
							<Button
								size='small'
								variant='simple'
								className='self-start'
								disabled={!newOwnerId || !canTransferOwnership}
								label={t('Transfer ownership')}
							/>
						</AlertDialog>
					</Card>

					<Card danger title={t('Delete workspace')} description={t('This deletes the workspace for every member. This action cannot be undone.')}>
						<Input
							name='deleteWorkspacePassword'
							type='password'
							label={t('Password')}
							value={deletePassword}
							onChange={(e) => setDeletePassword(e.target.value)}
							required
						/>
						<AlertDialog
							title={t('Delete workspace')}
							description={t('This deletes the workspace for every member. This action cannot be undone.')}
							confirmLabel={t('Delete')}
							confirmAction={() => deleteWorkspace.mutate({ password: deletePassword })}
						>
							<Button size='small' variant='danger' className='self-start' disabled={!deletePassword} label={t('Delete workspace')} />
						</AlertDialog>
					</Card>
				</>
			) : (
				<Card danger title={t('Leave workspace')} description={t('You can leave this workspace at any time.')}>
					<AlertDialog
						title={t('Leave workspace')}
						description={t('You will lose access to this workspace until you are invited again.')}
						confirmLabel={t('Leave')}
						confirmAction={() => leaveWorkspace.mutate()}
					>
						<Button size='small' variant='danger' className='self-start' label={t('Leave workspace')} />
					</AlertDialog>
				</Card>
			)}
		</div>
	);
}
