'use client';

import { ApiResponse } from '@/utils/types';
import { DashboardResponse } from '@/api/generated/contracts';
import { apiClient } from '../config';
import { queryKeys } from '../queryKeys';
import { useQuery } from '@tanstack/react-query';

export type GetWorkspaceDashboardDataResponse = ApiResponse<DashboardResponse>;

export function useGetWorkspaceDashboardData(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.workspaceDashboard, workspaceId],
		queryFn: () => apiClient<GetWorkspaceDashboardDataResponse>(`/${workspaceId}/dashboard/workspace-home`),
	});
}
