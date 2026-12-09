'use client';

import { apiClient, getApiErrorMessage } from '@/api/config';
import { getQueryClient } from '@/api/provider';
import { queryKeys } from '@/api/queryKeys';
import { ApiResponse } from '@/utils/types';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

export type AccountUser = {
	id: string;
	name: string;
	email: string;
	phone: string;
	avatar: string;
	locale: string;
	provider: 'credentials' | 'google';
	twoFactorEnabled: boolean;
};

export type AccountSession = {
	id: string;
	userAgent: string;
	ip: string;
	createdAt: string;
	lastSeenAt: string;
	current: boolean;
};

export function useGetAccountQuery() {
	return useQuery({
		queryKey: [queryKeys.account],
		queryFn: () => apiClient<ApiResponse<AccountUser>>('/auth/account'),
	});
}

export function useGetAccountSessionsQuery() {
	return useQuery({
		queryKey: [queryKeys.accountSessions],
		queryFn: () => apiClient<ApiResponse<AccountSession[]>>('/auth/account/sessions'),
	});
}

function useAccountMutation<TData>(props: {
	endpoint: string;
	successMessage: string;
	failureMessage: string;
	onSuccess?: (data: any) => void;
	extra?: Record<string, unknown>;
}) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (data: TData) => apiClient(props.endpoint, { method: 'POST', data }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t(props.successMessage));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.account] });
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.accountSessions] });
				props.onSuccess?.(data);
			} else toast.error(data?.message || t(props.failureMessage));
		},
		onError: (err) => toast.error(getApiErrorMessage(err, t(props.failureMessage))),
	});
}

export function useUpdateProfileMutation() {
	return useAccountMutation<{ name: string; phone: string; avatar: string; locale: string }>({
		endpoint: '/auth/account/profile',
		successMessage: 'Profile updated successfully',
		failureMessage: 'Could not update profile',
	});
}

export function useChangePasswordMutation() {
	return useAccountMutation<{ currentPassword: string; newPassword: string }>({
		endpoint: '/auth/account/password',
		successMessage: 'Password changed successfully',
		failureMessage: 'Could not change password',
	});
}

export function useChangeEmailMutation() {
	return useAccountMutation<{ email: string; password: string }>({
		endpoint: '/auth/account/email',
		successMessage: 'Check your new inbox to verify the address, then log in again',
		failureMessage: 'Could not change email',
	});
}

export function useDeleteAccountMutation(props: { onSuccess: () => void }) {
	return useAccountMutation<{ password: string }>({
		endpoint: '/auth/account/delete',
		successMessage: 'Account deleted',
		failureMessage: 'Could not delete account',
		onSuccess: props.onSuccess,
	});
}

export function useRevokeSessionMutation() {
	return useAccountMutation<{ sessionId: string }>({
		endpoint: '/auth/account/sessions/revoke',
		successMessage: 'Session revoked',
		failureMessage: 'Could not revoke session',
	});
}

export function useSetupTwoFactorMutation(props: { onSuccess: (secret: string, otpauthUri: string) => void }) {
	return useAccountMutation<{ password: string }>({
		endpoint: '/auth/account/2fa/setup',
		successMessage: 'Scan or enter the secret in your authenticator app',
		failureMessage: 'Could not start two-factor setup',
		onSuccess: (data) => props.onSuccess(data.data.secret, data.data.otpauthUri),
	});
}

export function useEnableTwoFactorMutation(props: { onSuccess: (recoveryCodes: string[]) => void }) {
	return useAccountMutation<{ code: string }>({
		endpoint: '/auth/account/2fa/enable',
		successMessage: 'Two-factor authentication enabled',
		failureMessage: 'Could not enable two-factor authentication',
		onSuccess: (data) => props.onSuccess(data.data.recoveryCodes),
	});
}

export function useDisableTwoFactorMutation() {
	return useAccountMutation<{ password: string }>({
		endpoint: '/auth/account/2fa/disable',
		successMessage: 'Two-factor authentication disabled',
		failureMessage: 'Could not disable two-factor authentication',
	});
}
