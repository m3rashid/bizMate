'use client';

import { apiClient } from '@/api/config';
import { queryKeys } from '@/api/queryKeys';
import { Agent, AgentRun, ApiResponse } from '@/utils/types';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

export function useGetAgentsQuery(workspaceId: string, enabled = true) {
	return useQuery({
		queryKey: [queryKeys.agents, workspaceId],
		queryFn: () => apiClient<ApiResponse<Agent[]>>(`/${workspaceId}/agents/all`),
		enabled,
	});
}

export function useUpdateAgentStatusMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: { agentId: string; status: Agent['status'] }) =>
			apiClient<ApiResponse<Agent>>(`/${workspaceId}/agents/one/${input.agentId}/status`, {
				method: 'POST',
				data: { status: input.status },
			}),
		onSuccess: () => queryClient.invalidateQueries({ queryKey: [queryKeys.agents, workspaceId] }),
	});
}

export function useCreateAgentRunMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: { agentId: string; prompt: string }) =>
			apiClient<ApiResponse<AgentRun>>(`/${workspaceId}/agents/one/${input.agentId}/runs`, {
				method: 'POST',
				data: { prompt: input.prompt },
			}),
		onSuccess: () => queryClient.invalidateQueries({ queryKey: [queryKeys.agentRuns, workspaceId] }),
	});
}
