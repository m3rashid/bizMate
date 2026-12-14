'use client';

import { apiClient } from '@/api/config';
import { queryKeys } from '@/api/queryKeys';
import { Agent, AgentConnection, AgentRun, AgentUsage, ApiResponse, ApprovalCard, ApprovalDetail } from '@/utils/types';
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

export function useGetApprovalCardsQuery(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.agentApprovals, workspaceId],
		queryFn: () => apiClient<ApiResponse<ApprovalCard[]>>(`/${workspaceId}/agents/approvals/all`),
	});
}

export function useGetApprovalDetailQuery(workspaceId: string, approvalId?: string) {
	return useQuery({
		queryKey: [queryKeys.agentApproval, workspaceId, approvalId],
		queryFn: () => apiClient<ApiResponse<ApprovalDetail>>(`/${workspaceId}/agents/approvals/one/${approvalId}`),
		enabled: !!approvalId,
	});
}

export function useDecideApprovalMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: { approvalId: string; decision: 'approve' | 'reject' }) =>
			apiClient<ApiResponse<null>>(`/${workspaceId}/agents/approvals/one/${input.approvalId}/decide`, {
				method: 'POST',
				data: { decision: input.decision },
			}),
		onSuccess: () => {
			queryClient.invalidateQueries({ queryKey: [queryKeys.agentApprovals, workspaceId] });
			queryClient.invalidateQueries({ queryKey: [queryKeys.agentRuns, workspaceId] });
		},
	});
}

export function useUndoActionMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (actionId: string) => apiClient<ApiResponse<unknown>>(`/${workspaceId}/agents/actions/one/${actionId}/undo`, { method: 'POST' }),
		onSuccess: () => {
			queryClient.invalidateQueries({ queryKey: [queryKeys.agentApprovals, workspaceId] });
			queryClient.invalidateQueries({ queryKey: [queryKeys.agentRuns, workspaceId] });
		},
	});
}

export function useGetAgentUsageQuery(workspaceId: string, enabled = true) {
	return useQuery({
		queryKey: [queryKeys.agentUsage, workspaceId],
		queryFn: () => apiClient<ApiResponse<AgentUsage>>(`/${workspaceId}/agents/usage`),
		enabled,
		refetchInterval: 30000,
	});
}

export function useGetConnectionsQuery(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.agentConnections, workspaceId],
		queryFn: () => apiClient<ApiResponse<AgentConnection[]>>(`/${workspaceId}/agents/connections/all`),
	});
}

export function useRevokeConnectionMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (connectionId: string) =>
			apiClient<ApiResponse<AgentConnection>>(`/${workspaceId}/agents/connections/one/${connectionId}/revoke`, { method: 'POST' }),
		onSuccess: () => queryClient.invalidateQueries({ queryKey: [queryKeys.agentConnections, workspaceId] }),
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
