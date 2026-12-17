'use client';

import { useCreateAgentRunMutation, useGetAgentRunQuery, useGetAgentUsageQuery, useGetAgentsQuery, useUpdateAgentStatusMutation } from '@/api/agents/client';
import { baseUrl, getApiErrorMessage } from '@/api/config';
import { usePermission } from '@/hooks/permission';
import { readStored, usePersistentState, writeStored } from '@/hooks/usePersistentState';
import { PERMISSION_READ, PERMISSION_UPDATE } from '@/utils/constants';
import { Agent, AgentAccountUsage, AgentStreamEvent } from '@/utils/types';
import { createContext, PropsWithChildren, useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { AgentChatMessage, applyStreamEvent, newId, runDetailToMessages } from './transcript';

type AgentSurfaceValue = {
	canUseAgent: boolean;
	isManager: boolean;
	agentsLoading: boolean;
	agent: Agent | undefined;
	open: boolean;
	openAgent: (prompt?: string) => void;
	closeAgent: () => void;
	resumeRun: (runId: string) => void;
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

export function AgentSurfaceProvider(props: PropsWithChildren<{ workspaceId: string; userId: string }>) {
	const { hasPermission } = usePermission();
	const canUseAgent = hasPermission('agent', PERMISSION_READ);
	const isManager = hasPermission('agent', PERMISSION_UPDATE);
	// survives reloads and page changes; applied after mount so hydration always matches
	const [open, setOpen] = usePersistentState(`bizmate:agent:open:${props.workspaceId}`, false);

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

	const openAgent = useCallback(
		(initialPrompt?: string) => {
			if (initialPrompt) setPendingPrompt(initialPrompt);
			setOpen(true);
		},
		[setOpen]
	);

	const closeAgent = useCallback(() => setOpen(false), [setOpen]);

	// the transcript is restored after mount and saved again whenever a run goes
	// idle; mid-stream partial text is not worth a storage write per delta
	const historyKey = `bizmate:agent:messages:${props.workspaceId}`;
	const historyHydrated = useRef(false);
	useEffect(() => {
		const storage = window.localStorage;
		if (!historyHydrated.current) {
			historyHydrated.current = true;
			const raw = readStored(storage, historyKey);
			if (raw !== null) {
				try {
					setMessages(JSON.parse(raw) as AgentChatMessage[]);
				} catch {
					// a corrupt transcript falls back to an empty chat
				}
			}
			return;
		}
		if (streaming) return;
		writeStored(storage, historyKey, JSON.stringify(messages.slice(-100)));
	}, [historyKey, messages, streaming]);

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

				setMessages((prev) => applyStreamEvent(prev, parsed));

				switch (parsed.type) {
					case 'usage': {
						const usage = payload.usage as { input_tokens?: number; output_tokens?: number } | undefined;
						setSessionUsage((prev) => ({ input: prev.input + (usage?.input_tokens ?? 0), output: prev.output + (usage?.output_tokens ?? 0) }));
						break;
					}
					case 'run.completed': {
						setStreaming(false);
						source.close();
						break;
					}
					case 'run.failed': {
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

	// past runs are replayed from the stored event log into the same transcript
	const [resumeRunId, setResumeRunId] = useState<string | undefined>(undefined);
	const runDetail = useGetAgentRunQuery(props.workspaceId, resumeRunId);
	const resumeRun = useCallback((runId: string) => setResumeRunId(runId), []);

	useEffect(() => {
		if (!runDetail.data) return;
		setMessages(runDetailToMessages(runDetail.data.data));
		setSessionUsage({ input: 0, output: 0 });
	}, [runDetail.data]);

	const sendPrompt = useCallback(async () => {
		const text = prompt.trim();
		if (!text || !agent || streaming) return;

		setPrompt('');
		setMessages((prev) => [...prev, { id: newId(), role: 'user', text }]);
		setStreaming(true);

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
			resumeRun,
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
			resumeRun,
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
