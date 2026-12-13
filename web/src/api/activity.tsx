'use client';

import { apiClient } from './config';
import { queryKeys } from './queryKeys';
import { Activity, ApiResponse, PaginationResponse } from '@/utils/types';
import { useQuery } from '@tanstack/react-query';

export type ActivityFilters = {
	userEmail?: string;
	objectType?: string;
	logLevel?: string;
	code?: string;
	from?: string;
	to?: string;
};

export function activityQueryString(filters: ActivityFilters, pagination?: { page: number; limit: number }) {
	const params = new URLSearchParams();
	if (pagination) {
		params.set('page', String(pagination.page));
		params.set('limit', String(pagination.limit));
	}
	for (const [key, value] of Object.entries(filters)) {
		if (value) params.set(key, value);
	}
	return params.toString();
}

export function useGetWorkspaceActivityQuery(workspaceId: string, page: number, limit: number, filters: ActivityFilters = {}) {
	return useQuery({
		queryKey: [queryKeys.workspaceActivity, workspaceId, page, limit, filters],
		queryFn: () =>
			apiClient<ApiResponse<PaginationResponse<Activity>>>(`/${workspaceId}/activity/all?${activityQueryString(filters, { page, limit })}`),
		staleTime: 0,
		refetchOnMount: 'always',
		refetchOnWindowFocus: true,
	});
}

export function useGetSingleUserActivity(workspaceId: string, userEmail: string, page: number, limit: number) {
	return useQuery({
		queryKey: [queryKeys.userActivity, workspaceId, userEmail, page],
		queryFn: () => apiClient<ApiResponse<Activity[]>>(`/${workspaceId}/activity/user/${userEmail}/all?page=${page}&limit=${limit}`),
		staleTime: 0,
		refetchOnMount: 'always',
		refetchOnWindowFocus: true,
	});
}
