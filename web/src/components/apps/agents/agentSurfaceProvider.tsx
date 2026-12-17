'use client';

import { useCreateAgentRunMutation, useGetAgentUsageQuery, useGetAgentsQuery, useUpdateAgentStatusMutation } from '@/api/agents/client';
import { baseUrl, getApiErrorMessage } from '@/api/config';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ, PERMISSION_UPDATE } from '@/utils/constants';
import { Agent, AgentAccountUsage, AgentStreamEvent } from '@/utils/types';
import { createContext, PropsWithChildren, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';

export type AgentChatMessage = {
	id: string;
	role: 'user' | 'assistant' | 'tool' | 'error';
	text: string;
	toolName?: string;
	approvalId?: string;
};

type AgentSurfaceValue = {
	canUseAgent: boolean;
	isManager: boolean;
	agentsLoading: boolean;
	agent: Agent | undefined;
	open: boolean;
	openAgent: (prompt?: string) => void;
	closeAgent: () => void;
	messages: AgentChatMessage[];
	prompt: string;
	setPrompt: (value: string) => void;
	sendPrompt: () => void;
	streaming: boolean;
	sessionUsage: { input: number; output: number };
	budget: AgentAccountUsage;
	pool: AgentAccountUsage;
	budgetExhausted: boolean;
	budgetWarning: boolean;
	usageLoaded: boolean;
	toggleAgentStatus: () => void;
	statusPending: boolean;
};

const AgentSurfaceContext = createContext<AgentSurfaceValue | null>(null);

const emptyAccount: AgentAccountUsage = { limit: 0, reserved: 0, used: 0, remaining: 0 };

function newId() {
	if (typeof crypto !== 'undefined' && crypto.randomUUID) return crypto.randomUUID();
	return Math.random().toString(36).slice(2);
}

export function AgentSurfaceProvider(props: PropsWithChildren<{ workspaceId: string; userId: string }>) {
	const { hasPermission } = usePermission();
	const canUseAgent = hasPermission('agent', PERMISSION_READ);
	const isManager = hasPermission('agent', PERMISSION_UPDATE);
	const [open, setOpen] = useState(false);

	const { data: agentsResponse, isPending: agentsLoading } = useGetAgentsQuery(props.workspaceId, canUseAgent);
	// the panel polls while open only: a closed panel must not spend requests every 30 s
	const { data: usageResponse } = useGetAgentUsageQuery(props.workspaceId, canUseAgent && open);
	const usage = usageResponse?.data;
	const pool = useMemo<AgentAccountUsage>(() => usage?.pool ?? emptyAccount, [usage]);
	const budget = useMemo<AgentAccountUsage>(() => usage?.my_allowance ?? emptyAccount, [usage]);
	const budgetExhausted = pool.limit <= 0 || budget.remaining <= 0;
	const budgetPercent = budget.limit > 0 ? ((budget.used + budget.reserved) / budget.limit) * 100 : 100;
	const budgetWarning = !budgetExhausted && budgetPercent >= 80;
	const usageLoaded = !!usageResponse;
	const agents = agentsResponse?.data ?? [];
	const agent = agents.find((item) => item.owner_id === props.userId && item.kind === 'builtin');

	const createRun = useCreateAgentRunMutation(props.workspaceId);
	const updateStatus = useUpdateAgentStatusMutation(props.workspaceId);

	const [pendingPrompt, setPendingPrompt] = useState<string | null>(null);
	const [messages, setMessages] = useState<AgentChatMessage[]>([]);
	const [prompt, setPrompt] = useState('');
	const [streaming, setStreaming] = useState(false);
	const [sessionUsage, setSessionUsage] = useState({ input: 0, output: 0 });

	const sourceRef = useRef<EventSource | null>(null);
	const assistantIdRef = useRef<string | null>(null);

	const openAgent = useCallback((initialPrompt?: string) => {
		if (initialPrompt) setPendingPrompt(initialPrompt);
		setOpen(true);
	}, []);

	const closeAgent = useCallback(() => setOpen(false), []);

	// a prompt handed over by the command bar lands in the composer
	useEffect(() => {
		if (open && pendingPrompt) {
			setPrompt(pendingPrompt);
			setPendingPrompt(null);
		}
	}, [open, pendingPrompt]);

	const startStream = useCallback(
		(runId: string) => {
			sourceRef.current?.close();
			const source = new EventSource(`${baseUrl}/${props.workspaceId}/agents/runs/${runId}/stream`, { withCredentials: true });
			sourceRef.current = source;

			source.onmessage = (event) => {
				let parsed: AgentStreamEvent;
				try {
					parsed = JSON.parse(event.data) as AgentStreamEvent;
				} catch {
					return;
				}
				const payload = parsed.payload ?? {};

				switch (parsed.type) {
					case 'text.delta': {
						const text = String(payload.text ?? '');
						if (!text) break;
						if (!assistantIdRef.current) {
							assistantIdRef.current = newId();
							const id = assistantIdRef.current;
							setMessages((prev) => [...prev, { id, role: 'assistant', text }]);
						} else {
							const id = assistantIdRef.current;
							setMessages((prev) => prev.map((message) => (message.id === id ? { ...message, text: message.text + text } : message)));
						}
						break;
					}
					case 'tool.proposed': {
						setMessages((prev) => [...prev, { id: newId(), role: 'tool', toolName: String(payload.tool ?? ''), text: 'running…' }]);
						break;
					}
					case 'approval.required': {
						setMessages((prev) => [
							...prev,
							{
								id: newId(),
								role: 'tool',
								toolName: String(payload.tool ?? ''),
								text: 'Approval required',
								approvalId: String(payload.approvalId ?? ''),
							},
						]);
						break;
					}
					case 'tool.result': {
						setMessages((prev) => [...prev, { id: newId(), role: 'tool', toolName: String(payload.tool ?? ''), text: String(payload.result ?? '') }]);
						break;
					}
					case 'usage': {
						const usage = payload.usage as { input_tokens?: number; output_tokens?: number } | undefined;
						setSessionUsage((prev) => ({ input: prev.input + (usage?.input_tokens ?? 0), output: prev.output + (usage?.output_tokens ?? 0) }));
						break;
					}
					case 'budget.warning': {
						setMessages((prev) => [...prev, { id: newId(), role: 'tool', toolName: 'Budget', text: '80% of the allowance is used' }]);
						break;
					}
					case 'run.completed': {
						setStreaming(false);
						source.close();
						break;
					}
					case 'run.failed': {
						const code = payload.code ? String(payload.code) : '';
						setMessages((prev) => [...prev, { id: newId(), role: 'error', text: code ? `Run failed: ${code}` : 'Run failed' }]);
						setStreaming(false);
						source.close();
						break;
					}
				}
			};

			source.onerror = () => {
				// the browser retries while CONNECTING; CLOSED means it gave up
				if (source.readyState === EventSource.CLOSED) setStreaming(false);
			};
		},
		[props.workspaceId]
	);

	const sendPrompt = useCallback(async () => {
		const text = prompt.trim();
		if (!text || !agent || streaming) return;

		setPrompt('');
		setMessages((prev) => [...prev, { id: newId(), role: 'user', text }]);
		setStreaming(true);
		assistantIdRef.current = null;

		try {
			const created = await createRun.mutateAsync({ agentId: agent.id, prompt: text });
			startStream(created.data.id);
		} catch (error) {
			setStreaming(false);
			setMessages((prev) => [...prev, { id: newId(), role: 'error', text: getApiErrorMessage(error) }]);
		}
	}, [prompt, agent, streaming, createRun, startStream]);

	const toggleAgentStatus = useCallback(() => {
		if (!agent) return;
		updateStatus.mutate({ agentId: agent.id, status: agent.status === 'active' ? 'paused' : 'active' });
	}, [agent, updateStatus]);

	useEffect(() => {
		return () => sourceRef.current?.close();
	}, []);

	const value = useMemo<AgentSurfaceValue>(
		() => ({
			canUseAgent,
			isManager,
			agentsLoading,
			agent,
			open,
			openAgent,
			closeAgent,
			messages,
			prompt,
			setPrompt,
			sendPrompt,
			streaming,
			sessionUsage,
			budget,
			pool,
			budgetExhausted,
			budgetWarning,
			usageLoaded,
			toggleAgentStatus,
			statusPending: updateStatus.isPending,
		}),
		[
			canUseAgent,
			isManager,
			agentsLoading,
			agent,
			open,
			openAgent,
			closeAgent,
			messages,
			prompt,
			sendPrompt,
			streaming,
			sessionUsage,
			budget,
			pool,
			budgetExhausted,
			budgetWarning,
			usageLoaded,
			toggleAgentStatus,
			updateStatus.isPending,
		]
	);

	return <AgentSurfaceContext.Provider value={value}>{props.children}</AgentSurfaceContext.Provider>;
}

export function useAgentSurface() {
	const value = useContext(AgentSurfaceContext);
	if (!value) throw new Error('useAgentSurface must be used inside AgentSurfaceProvider');
	return value;
}
