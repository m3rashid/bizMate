'use client';

import { apiClient } from '@/api/config';
import { queryKeys } from '@/api/queryKeys';
import { AgentDetail, AgentRunDetail, AgentUndoRequested, CreateAgentRequest, UpdateAgentScopesRequest } from '@/api/generated/contracts';
import {
	Agent,
	AgentConnection,
	AgentRun,
	AgentUsage,
	ApiResponse,
	ApprovalCard,
	ApprovalDetail,
	ExternalClients,
	WorkspaceAgentPolicy,
} from '@/utils/types';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';

export function useGetAgentsQuery(workspaceId: string, enabled = true) {
	return useQuery({
		queryKey: [queryKeys.agents, workspaceId],
		queryFn: () => apiClient<ApiResponse<Agent[]>>(`/${workspaceId}/agents/all`),
		enabled,
	});
}

export function useGetAgentQuery(workspaceId: string, agentId?: string, enabled = true) {
	return useQuery({
		queryKey: [queryKeys.agent, workspaceId, agentId],
		queryFn: () => apiClient<ApiResponse<AgentDetail>>(`/${workspaceId}/agents/one/${agentId}`),
		enabled: !!agentId && enabled,
	});
}

export function useCreateAgentMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: CreateAgentRequest) =>
			apiClient<ApiResponse<AgentDetail>>(`/${workspaceId}/agents/create`, { method: 'POST', data: input }),
		onSuccess: () => queryClient.invalidateQueries({ queryKey: [queryKeys.agents, workspaceId] }),
	});
}

export function useUpdateAgentScopesMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: { agentId: string; scopes: UpdateAgentScopesRequest['scopes'] }) =>
			apiClient<ApiResponse<AgentDetail>>(`/${workspaceId}/agents/one/${input.agentId}/scopes`, {
				method: 'POST',
				data: { scopes: input.scopes },
			}),
		onSuccess: (_data, input) => {
			queryClient.invalidateQueries({ queryKey: [queryKeys.agents, workspaceId] });
			queryClient.invalidateQueries({ queryKey: [queryKeys.agent, workspaceId, input.agentId] });
		},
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
		mutationFn: (input: { approvalId: string; decision: 'approve' | 'reject'; input?: unknown }) =>
			apiClient<ApiResponse<null>>(`/${workspaceId}/agents/approvals/one/${input.approvalId}/decide`, {
				method: 'POST',
				data: { decision: input.decision, input: input.input },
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

export function useGetAgentRunsQuery(workspaceId: string, agentId?: string, enabled = true) {
	return useQuery({
		queryKey: [queryKeys.agentRuns, workspaceId, agentId],
		queryFn: () => apiClient<ApiResponse<AgentRun[]>>(`/${workspaceId}/agents/one/${agentId}/runs`),
		enabled: !!agentId && enabled,
	});
}

export function useGetAgentRunQuery(workspaceId: string, runId?: string) {
	return useQuery({
		queryKey: [queryKeys.agentRuns, workspaceId, 'detail', runId],
		queryFn: () => apiClient<ApiResponse<AgentRunDetail>>(`/${workspaceId}/agents/runs/${runId}`),
		enabled: !!runId,
	});
}

export function useUndoRunMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (runId: string) => apiClient<ApiResponse<AgentUndoRequested>>(`/${workspaceId}/agents/runs/${runId}/undo`, { method: 'POST' }),
		onSuccess: () => {
			queryClient.invalidateQueries({ queryKey: [queryKeys.agentRuns, workspaceId] });
			queryClient.invalidateQueries({ queryKey: [queryKeys.agentApprovals, workspaceId] });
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

export function useRequestAgentBudgetMutation(workspaceId: string) {
	return useMutation({
		mutationFn: () => apiClient<ApiResponse<null>>(`/${workspaceId}/agents/usage/request`, { method: 'POST' }),
	});
}

export function useUpdateAgentAllowanceMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: { userId: string; limit: number }) =>
			apiClient<ApiResponse<unknown>>(`/${workspaceId}/agents/usage/allowance`, {
				method: 'POST',
				data: { user_id: input.userId, limit: input.limit },
			}),
		onSuccess: () => queryClient.invalidateQueries({ queryKey: [queryKeys.agentUsage, workspaceId] }),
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

export function useApproveConnectionMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (connectionId: string) =>
			apiClient<ApiResponse<AgentConnection>>(`/${workspaceId}/agents/connections/one/${connectionId}/approve`, { method: 'POST' }),
		onSuccess: () => queryClient.invalidateQueries({ queryKey: [queryKeys.agentConnections, workspaceId] }),
	});
}

export function useGetAgentPolicyQuery(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.agentPolicy, workspaceId],
		queryFn: () => apiClient<ApiResponse<WorkspaceAgentPolicy>>(`/${workspaceId}/agents/settings/policy`),
	});
}

export function useUpdateAgentPolicyMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (body: Partial<WorkspaceAgentPolicy>) =>
			apiClient<ApiResponse<WorkspaceAgentPolicy>>(`/${workspaceId}/agents/settings/policy`, { method: 'POST', data: body }),
		onSuccess: () => queryClient.invalidateQueries({ queryKey: [queryKeys.agentPolicy, workspaceId] }),
	});
}

export function useGetExternalClientsQuery(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.externalClients, workspaceId],
		queryFn: () => apiClient<ApiResponse<ExternalClients>>(`/${workspaceId}/agents/settings/clients`),
	});
}

export function useAllowClientMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (body: { client_id: string; max_scopes: string[]; require_approval: boolean }) =>
			apiClient<ApiResponse<unknown>>(`/${workspaceId}/agents/settings/clients/allow`, { method: 'POST', data: body }),
		onSuccess: () => queryClient.invalidateQueries({ queryKey: [queryKeys.externalClients, workspaceId] }),
	});
}

export function useRemoveAllowedClientMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (clientId: string) =>
			apiClient<ApiResponse<unknown>>(`/${workspaceId}/agents/settings/clients/remove`, { method: 'POST', data: { client_id: clientId } }),
		onSuccess: () => queryClient.invalidateQueries({ queryKey: [queryKeys.externalClients, workspaceId] }),
	});
}

export function useApprovePendingClientMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (input: { clientId: string; max_scopes: string[]; require_approval: boolean }) =>
			apiClient<ApiResponse<unknown>>(`/${workspaceId}/agents/settings/clients/${input.clientId}/approve`, {
				method: 'POST',
				data: { max_scopes: input.max_scopes, require_approval: input.require_approval },
			}),
		onSuccess: () => queryClient.invalidateQueries({ queryKey: [queryKeys.externalClients, workspaceId] }),
	});
}

export function useRejectPendingClientMutation(workspaceId: string) {
	const queryClient = useQueryClient();
	return useMutation({
		mutationFn: (clientId: string) =>
			apiClient<ApiResponse<unknown>>(`/${workspaceId}/agents/settings/clients/${clientId}/reject`, { method: 'POST' }),
		onSuccess: () => queryClient.invalidateQueries({ queryKey: [queryKeys.externalClients, workspaceId] }),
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
