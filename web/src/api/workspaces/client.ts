'use client';

import { queryKeys } from '../queryKeys';
import { apiClient, getApiErrorMessage } from '@/api/config';
import { getQueryClient } from '@/api/provider';
import { WorkspaceMember } from './members';
import { ApiResponse, Workspace, WorkspaceInvite, WorkspaceInviteRecord } from '@/utils/types';
import { useMutation, useQuery } from '@tanstack/react-query';
import { RefObject } from 'react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export type { WorkspaceMember } from './members';
export { workspaceMemberOptions } from './members';

// Member lookup for pickers: needs only workspace membership, unlike the paginated users list (user-management permission).
export async function checkWorkspaceExists(workspaceId: string) {
	try {
		const res = await apiClient<ApiResponse<unknown>>(`/auth/${workspaceId}/check-workspace`);
		return !!res;
	} catch {
		return false;
	}
}

export function useGetWorkspaceMembersQuery(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.users, workspaceId, 'members'],
		queryFn: () => apiClient<ApiResponse<WorkspaceMember[]>>(`/auth/${workspaceId}/members`),
	});
}

export function useGetWorkspaceListQuery() {
	return useQuery({
		queryKey: [queryKeys.workspaces],
		queryFn: () => apiClient<ApiResponse<Workspace[]>>('/auth/workspaces'),
		// also read on every workspace page for the accent color: fresh enough to be useful, but no refetch per navigation
		staleTime: 60 * 1000,
		refetchOnWindowFocus: true,
	});
}

export function useCreateWorkspaceMutation(props: { onSuccess: () => void }) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.workspaces],
		mutationFn: (data: { name: string; description: string; color: string }) => apiClient('/auth/workspaces/create', { method: 'POST', data: data }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Workspace created successfully'));
				props.onSuccess();
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.workspaces] });
			} else toast.error(data?.message || t('Failed to create workspace'));
		},
	});
}

function getWorkspaceInviteList() {
	return apiClient<ApiResponse<WorkspaceInvite[]>>('/auth/invites/all');
}

export function useGetWorkspaceInviteListQuery() {
	return useQuery({
		queryKey: [queryKeys.workspaceInvites],
		queryFn: getWorkspaceInviteList,
		staleTime: 0,
		refetchOnMount: 'always',
		refetchOnWindowFocus: true,
	});
}

// pending invites sent from this workspace (HR view), not the ones addressed to me
export function useGetWorkspaceInvitesQuery(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.workspaceInvites, workspaceId, 'workspace'],
		queryFn: () => apiClient<ApiResponse<WorkspaceInviteRecord[]>>(`/auth/${workspaceId}/invites`),
		staleTime: 0,
		refetchOnMount: 'always',
		refetchOnWindowFocus: true,
	});
}

export function useSendWorkspaceInviteMutation(formRef: RefObject<HTMLFormElement | null>, workspaceId: string | string[]) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.workspaceInvites],
		mutationFn: (data: { email: string }) => apiClient(`/auth/${workspaceId}/invites/send`, { method: 'POST', data }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Invite sent successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.workspaceInvites] });
				if (formRef.current) formRef.current.reset();
			} else toast.error(data?.message || t('Failed to send invite'));
		},
	});
}

export function useRevokeWorkspaceInviteMutation(currentWorkspaceId?: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.workspaceInvites],
		mutationFn: (data: { inviteId: string }) => apiClient(`/auth/${currentWorkspaceId}/invites/revoke`, { method: 'POST', data }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('You revoked the invite'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.workspaceInvites] });
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.workspaces] });
			} else toast.error(data?.message || t('Failed to revoke invite'));
		},
	});
}

export function useRespondToWorkspaceInviteMutation() {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.workspaceInvites],
		mutationFn: (data: { inviteId: string; accepted: boolean; token?: string }) => apiClient('/auth/invites/respond', { method: 'POST', data }),
		onSuccess: (res, data) => {
			if (res && res.success) {
				toast.success(res.message || t(data.accepted ? 'You accepted the invite' : 'You rejected the invite'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.workspaceInvites] });
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.workspaces] });
			} else toast.error(res.message || t('Failed to respond to this invite'));
		},
		onError: (err) => toast.error(getApiErrorMessage(err, t('Failed to respond to this invite'))),
	});
}

export function useResendWorkspaceInviteMutation() {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.workspaceInvites],
		mutationFn: (data: { inviteId: string }) => apiClient('/auth/invites/resend', { method: 'POST', data }),
		onSuccess: (res) => {
			if (res && res.success) toast.success(res.message || t('Invitation email sent again'));
			else toast.error(res.message || t('Failed to send the invitation email'));
		},
		onError: (err) => toast.error(getApiErrorMessage(err, t('Failed to send the invitation email'))),
	});
}

export function useUpdateWorkspaceMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.workspaces],
		mutationFn: (data: { name: string; color: string; description: string }) =>
			apiClient(`/auth/${workspaceId}/workspace/update`, { method: 'POST', data }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Workspace updated successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.workspaces] });
			} else toast.error(data?.message || t('Failed to update workspace'));
		},
		onError: (err) => toast.error(getApiErrorMessage(err, t('Failed to update workspace'))),
	});
}

export function useDeleteWorkspaceMutation(workspaceId: string, props: { onSuccess: () => void }) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.workspaces],
		mutationFn: (data: { password: string }) => apiClient(`/auth/${workspaceId}/workspace/delete`, { method: 'POST', data }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Workspace deleted successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.workspaces] });
				props.onSuccess();
			} else toast.error(data?.message || t('Failed to delete workspace'));
		},
		onError: (err) => toast.error(getApiErrorMessage(err, t('Failed to delete workspace'))),
	});
}

export function useTransferWorkspaceOwnershipMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.workspaces],
		mutationFn: (data: { userId: string }) => apiClient(`/auth/${workspaceId}/workspace/transfer-ownership`, { method: 'POST', data }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Workspace ownership transferred successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.workspaces] });
			} else toast.error(data?.message || t('Failed to transfer workspace ownership'));
		},
		onError: (err) => toast.error(getApiErrorMessage(err, t('Failed to transfer workspace ownership'))),
	});
}

export function useLeaveWorkspaceMutation(workspaceId: string, props: { onSuccess: () => void }) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.workspaces],
		mutationFn: () => apiClient(`/auth/${workspaceId}/workspace/leave`, { method: 'POST' }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('You left the workspace'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.workspaces] });
				props.onSuccess();
			} else toast.error(data?.message || t('Failed to leave workspace'));
		},
		onError: (err) => toast.error(getApiErrorMessage(err, t('Failed to leave workspace'))),
	});
}
