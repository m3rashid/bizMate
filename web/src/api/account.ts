'use client';

import { apiClient, getApiErrorMessage } from '@/api/config';
import { getQueryClient } from '@/api/provider';
import { queryKeys } from '@/api/queryKeys';
import { PublicConfig } from '@/api/generated/contracts';
import { Activity, ApiResponse, PaginationResponse } from '@/utils/types';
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
	recoveryCodesRemaining: number;
	passkeysEnabled: boolean;
};

export type AccountPasskey = {
	id: string;
	name: string;
	createdAt: string;
	lastUsedAt: string | null;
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
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.securityActivity] });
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

export function useRegenerateRecoveryCodesMutation(props: { onSuccess: (codes: string[]) => void }) {
	return useAccountMutation<{ password: string }>({
		endpoint: '/auth/account/2fa/recovery-codes',
		successMessage: 'Recovery codes regenerated',
		failureMessage: 'Could not regenerate recovery codes',
		onSuccess: (data) => props.onSuccess(data.data.recoveryCodes),
	});
}

export function useGetPasskeysQuery(enabled = true) {
	return useQuery({
		queryKey: [queryKeys.accountPasskeys],
		queryFn: () => apiClient<ApiResponse<AccountPasskey[]>>('/auth/account/passkeys'),
		enabled,
	});
}

export function useBeginPasskeyRegistrationMutation() {
	return useMutation({
		mutationFn: (data: { password: string }) => apiClient<any>('/auth/account/passkeys/register/begin', { method: 'POST', data }),
	});
}

export function useFinishPasskeyRegistrationMutation(props: { onSuccess: () => void }) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (data: { name: string; credential: unknown }) =>
			apiClient<ApiResponse<AccountPasskey>>(`/auth/account/passkeys/register/finish?name=${encodeURIComponent(data.name)}`, {
				method: 'POST',
				data: data.credential,
			}),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Passkey registered'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.accountPasskeys] });
				props.onSuccess();
			} else toast.error(data?.message || t('Could not register passkey'));
		},
		onError: (err) => toast.error(getApiErrorMessage(err, t('Could not register passkey'))),
	});
}

export function useDeletePasskeyMutation() {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (data: { id: string; password: string }) => apiClient<ApiResponse<null>>('/auth/account/passkeys/delete', { method: 'POST', data }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Passkey removed'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.accountPasskeys] });
			} else toast.error(data?.message || t('Could not remove passkey'));
		},
		onError: (err) => toast.error(getApiErrorMessage(err, t('Could not remove passkey'))),
	});
}

export function useBeginPasskeyLoginMutation() {
	return useMutation({
		mutationFn: (data: { challenge: string }) => apiClient<any>('/auth/login/2fa/passkey/begin', { method: 'POST', data }),
	});
}

export function useFinishPasskeyLoginMutation() {
	return useMutation({
		mutationFn: (credential: unknown) => apiClient<any>('/auth/login/2fa/passkey/finish', { method: 'POST', data: credential }),
	});
}

export function useBeginPasskeyPrimaryLoginMutation() {
	return useMutation({
		mutationFn: () => apiClient<any>('/auth/login/passkey/begin', { method: 'POST' }),
	});
}

export function useFinishPasskeyPrimaryLoginMutation() {
	return useMutation({
		mutationFn: (credential: unknown) => apiClient<any>('/auth/login/passkey/finish', { method: 'POST', data: credential }),
	});
}

export function useRequestEmailOtpMutation() {
	return useMutation({
		mutationFn: (data: { challenge: string }) => apiClient<any>('/auth/login/2fa/email', { method: 'POST', data }),
	});
}

export function usePublicConfigQuery() {
	return useQuery({
		queryKey: [queryKeys.publicConfig],
		queryFn: () => apiClient<ApiResponse<PublicConfig>>('/auth/public-config'),
	});
}

export function useGetSecurityActivityQuery(page: number, limit: number, filters: { code?: string; from?: string; to?: string }) {
	const params = new URLSearchParams({ page: String(page), limit: String(limit) });
	if (filters.code) params.set('code', filters.code);
	if (filters.from) params.set('from', filters.from);
	if (filters.to) params.set('to', filters.to);
	return useQuery({
		queryKey: [queryKeys.securityActivity, page, limit, filters],
		queryFn: () => apiClient<ApiResponse<PaginationResponse<Activity>>>('/auth/account/security-activity?' + params.toString()),
	});
}
