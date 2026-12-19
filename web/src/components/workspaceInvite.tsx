import { useParams } from '@tanstack/react-router';

import {
	useGetWorkspaceInviteListQuery,
	useGetWorkspaceInvitesQuery,
	useResendWorkspaceInviteMutation,
	useRespondToWorkspaceInviteMutation,
	useRevokeWorkspaceInviteMutation,
	useSendWorkspaceInviteMutation,
} from '@/api/workspaces/client';
import { apiClient } from '@/api/config';
import { getQueryClient } from '@/api/provider';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { PingLoader } from '@/components/lib/loaders';
import { UnAuthorized } from '@/components/lib/notFound';
import { Tooltip } from '@/components/lib/tooltip';
import { useFormatDateTime } from '@/hooks/dateLocale';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_CREATE, PERMISSION_DELETE } from '@/utils/constants';
import { cn } from '@/utils/helpers';
import { WorkspaceInvite } from '@/utils/types';
import UserPlusIcon from '@heroicons/react/24/outline/UserPlusIcon';
import { FormEvent, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

export type WorkspaceInviteItemProps = WorkspaceInvite & { currentUserId: string; currentWorkspaceId?: string; inviteToken?: string };

// UI hint only: the API verifies the signature before adding any membership.
function getInviteClaimsFromToken(token?: string) {
	if (!token) return null;
	try {
		const payload = token.split('.')[1];
		const encoded = payload.replace(/-/g, '+').replace(/_/g, '/');
		const claims = JSON.parse(atob(encoded.padEnd(Math.ceil(encoded.length / 4) * 4, '=')));
		return {
			inviteId: typeof claims.inviteId === 'string' ? (claims.inviteId as string) : null,
			email: typeof claims.email === 'string' ? (claims.email as string) : null,
		};
	} catch {
		return null;
	}
}

export function WorkspaceInviteItem(invite: WorkspaceInviteItemProps) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const { mutate: acceptOrReject, isPending: acceptOrRejectPending } = useRespondToWorkspaceInviteMutation();
	const { mutate: resendInvite, isPending: resendPending } = useResendWorkspaceInviteMutation();
	const { mutate: revokeInvite, isPending: revokeInvitePending } = useRevokeWorkspaceInviteMutation(invite.currentWorkspaceId);

	return (
		<div className='mb-6 rounded-lg shadow-xs ring-1 ring-gray-100'>
			<div className='mb-2 p-2.5 text-sm font-semibold'>
				{invite.workspace_name}
				{invite.inviteToken ? null : (
					<p className='mt-1 text-xs font-normal text-gray-500'>
						{t('Open the invitation link we emailed to {{email}} to verify your email.', { email: invite.email })}
					</p>
				)}
			</div>
			<div className='flex w-full items-center rounded-lg'>
				{invite.inviteToken ? (
					<button
						disabled={acceptOrRejectPending}
						className='grow cursor-pointer rounded-bl-lg border-r-2 border-gray-200 p-2.5 text-center hover:bg-gray-200'
						onClick={() => acceptOrReject({ inviteId: invite.invite_id, accepted: true, token: invite.inviteToken })}
					>
						{t('Accept')}
					</button>
				) : (
					<button
						type='button'
						disabled={resendPending}
						className='grow cursor-pointer rounded-bl-lg border-r-2 border-gray-200 p-2.5 text-center hover:bg-gray-200 disabled:cursor-not-allowed disabled:opacity-60'
						onClick={() => resendInvite({ inviteId: invite.invite_id })}
					>
						{t('Resend email')}
					</button>
				)}
				<button
					disabled={acceptOrRejectPending}
					onClick={() => acceptOrReject({ inviteId: invite.invite_id, accepted: false })}
					className={cn(
						'grow cursor-pointer p-2.5 text-center hover:bg-gray-200',
						invite.currentWorkspaceId && invite.created_by_id === invite.currentUserId ? '' : 'rounded-br-lg'
					)}
				>
					{t('Reject')}
				</button>

				{hasPermission('workspace_invite', PERMISSION_DELETE) ? (
					<button
						disabled={revokeInvitePending}
						onClick={() => revokeInvite({ inviteId: invite.invite_id })}
						className='grow cursor-pointer rounded-br-lg border-l-2 border-gray-200 p-2.5 text-center hover:bg-gray-200'
					>
						{t('Revoke')}
					</button>
				) : null}
			</div>
		</div>
	);
}

export function WorkspaceInvites(props: { currentUserId: string; currentUserEmail?: string; inviteToken?: string }) {
	const { t } = useTranslation();
	const params = useParams({ strict: false });
	const { data: workspaceInvites } = useGetWorkspaceInviteListQuery();
	const claims = getInviteClaimsFromToken(props.inviteToken);
	const verifiedInviteId = claims?.inviteId;

	// the invite list only holds invitations for the signed-in address: warn when the link belongs to another account
	const inviteForOtherAccount = claims?.email && props.currentUserEmail && claims.email.toLowerCase() !== props.currentUserEmail.toLowerCase();

	if (inviteForOtherAccount) {
		return (
			<div className='@vsm:min-w-80 @vmd:max-w-lg w-full grow rounded-lg border border-dashed border-gray-300 p-8 text-center'>
				<UserPlusIcon className='mx-auto h-7 w-7 text-gray-400' />
				<span className='mt-2 block text-sm font-semibold text-gray-900'>{t('This invitation is for {{email}}', { email: claims.email })}</span>
				<p className='mt-1 text-sm text-gray-500'>
					{t('You are signed in as {{current}}. Sign in with the invited account to accept it.', { current: props.currentUserEmail })}
				</p>
				<button
					type='button'
					className='bg-primary mt-4 cursor-pointer rounded-lg px-4 py-2 text-sm text-white hover:opacity-90'
					onClick={async () => {
						try {
							await apiClient('/auth/logout', { method: 'POST' });
						} finally {
							getQueryClient().clear();
							window.location.assign(`/auth/login?next=${encodeURIComponent(`/app?inviteToken=${props.inviteToken}`)}`);
						}
					}}
				>
					{t('Switch account')}
				</button>
			</div>
		);
	}

	if (!workspaceInvites) return <PingLoader className='mt-8 h-12 w-12 border-8' />;
	if (workspaceInvites.data.length === 0) {
		return (
			<div className='@vsm:min-w-80 @vmd:max-w-lg w-full grow cursor-not-allowed rounded-lg border border-dashed border-gray-300 p-8 text-center'>
				<UserPlusIcon className='mx-auto h-7 w-7 text-gray-400' />
				<span className='mt-2 block text-sm font-semibold text-gray-900'>{t('No pending invitations')}</span>
			</div>
		);
	}

	return (
		<div className='@vmd:max-w-lg min-w-72 grow'>
			<div className='flex items-center justify-between'>
				<h2 className='mb-4 font-semibold'>{t('Your invitations')}</h2>
				<Tooltip label={t('Users')} />
			</div>

			{workspaceInvites.data.map((invite) => (
				<WorkspaceInviteItem
					key={invite.invite_id}
					currentUserId={props.currentUserId}
					currentWorkspaceId={params.workspaceId as string}
					inviteToken={invite.invite_id === verifiedInviteId ? props.inviteToken : undefined}
					{...invite}
				/>
			))}
		</div>
	);
}

export function WorkspacePendingInvites() {
	const { t } = useTranslation();
	const params = useParams({ strict: false });
	const workspaceId = params.workspaceId as string;
	const { hasPermission } = usePermission();
	const formatDateTime = useFormatDateTime();
	const { data: invites, isLoading } = useGetWorkspaceInvitesQuery(workspaceId);
	const { mutate: revokeInvite, isPending: revokeInvitePending } = useRevokeWorkspaceInviteMutation(workspaceId);

	const pending = invites?.data ?? [];
	if (isLoading) return <PingLoader className='mt-8 h-12 w-12 border-8' />;

	return (
		<div className='@vmd:max-w-lg w-full grow'>
			<h2 className='my-4 font-semibold'>{t('Pending invitations')}</h2>
			{pending.length === 0 ? (
				<div className='w-full rounded-lg border border-dashed border-gray-300 p-8 text-center'>
					<UserPlusIcon className='mx-auto h-7 w-7 text-gray-400' />
					<span className='mt-2 block text-sm font-semibold text-gray-900'>{t('No pending invitations')}</span>
				</div>
			) : (
				<div className='flex flex-col gap-2'>
					{pending.map((invite) => (
						<div key={invite.id} className='flex items-center justify-between gap-3 rounded-lg p-2.5 shadow-xs ring-1 ring-gray-100'>
							<div className='min-w-0'>
								<p className='truncate text-sm font-semibold'>{invite.email}</p>
								<p className='text-xs text-gray-500'>{formatDateTime(invite.created_at)}</p>
							</div>
							{hasPermission('workspace_invite', PERMISSION_DELETE) ? (
								<button
									disabled={revokeInvitePending}
									onClick={() => revokeInvite({ inviteId: invite.id })}
									className='text-danger shrink-0 rounded-lg px-3 py-1.5 text-sm hover:bg-gray-100 disabled:cursor-not-allowed disabled:opacity-50'
								>
									{t('Revoke')}
								</button>
							) : null}
						</div>
					))}
				</div>
			)}
		</div>
	);
}

export function SendWorkspaceInvite() {
	const { t } = useTranslation();
	const params = useParams({ strict: false });
	const formRef = useRef<HTMLFormElement>(null);
	const { hasPermission } = usePermission();
	const { mutate: sendWorkspaceInvite, isPending } = useSendWorkspaceInviteMutation(formRef, params.workspaceId as string);

	async function onSubmit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		e.stopPropagation();
		const formData = Object.fromEntries(new FormData(e.currentTarget).entries());
		if (!formData.email) {
			toast.error(t('Email is required'));
			return;
		}
		sendWorkspaceInvite({ email: formData.email as string });
	}

	if (!hasPermission('workspace_invite', PERMISSION_CREATE)) return <UnAuthorized />;
	if (!params.workspaceId) return null;
	return (
		<div className='@vmd:max-w-md w-full grow'>
			<h2 className='my-4 font-semibold'>{t('Invite a member to your workspace')}</h2>
			<p className='mb-4 text-sm text-gray-500'>{t('New members join with the Member role (read access). You can change their role later in HR.')}</p>
			<form className='@vsm:max-w-xl @vlg:flex-row flex flex-col items-end justify-center gap-4' onSubmit={onSubmit} ref={formRef}>
				<Input name='email' type='email' label={t('Member email')} placeholder='rashid@bizmate.com' required className='w-full grow' />
				<Button
					size='small'
					type='submit'
					className='h-[35px] w-44'
					label={t('Send invitation')}
					disabled={isPending}
					{...(isPending ? { RightIcon: <PingLoader /> } : {})}
				/>
			</form>
		</div>
	);
}
