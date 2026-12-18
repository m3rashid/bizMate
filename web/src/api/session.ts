'use client';

import { apiClient } from '@/api/config';
import { PartialUser } from '@/api/generated/contracts';
import { getQueryClient } from '@/api/provider';
import { queryKeys } from '@/api/queryKeys';
import { ApiResponse } from '@/utils/types';
import { queryOptions, useQuery } from '@tanstack/react-query';

// The token cookie is HttpOnly, so the client learns who it is from the API, never from the cookie.
export const currentUserQuery = queryOptions({
	queryKey: [queryKeys.account, 'session'],
	queryFn: () => apiClient<ApiResponse<PartialUser>>('/auth/user'),
	staleTime: 5 * 60 * 1000,
	retry: false,
});

export function useCurrentUser() {
	return useQuery(currentUserQuery);
}

// A 401 probe is not a dead session: never log the user out for a business answer.
export const workspacesQuery = queryOptions({
	queryKey: [queryKeys.workspaces],
	queryFn: () => apiClient<ApiResponse<Array<{ id: string }>>>('/auth/workspaces'),
	staleTime: 60 * 1000,
	retry: false,
});

export async function logout() {
	// the cookie is HttpOnly: only the backend can clear it
	await apiClient('/auth/logout', { method: 'POST' }).catch(() => undefined);
	getQueryClient().clear();
	window.location.replace('/auth/login');
}
