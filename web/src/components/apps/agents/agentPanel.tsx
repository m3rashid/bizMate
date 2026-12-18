'use client';

import {
	useCreateAgentMutation,
	useGetAgentQuery,
	useGetAgentRunsQuery,
	useUndoRunMutation,
	useUpdateAgentScopesMutation,
} from '@/api/agents/client';
import { getApiErrorMessage } from '@/api/config';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ } from '@/utils/constants';
import { cn } from '@/utils/helpers';
import { PermissionObjectType } from '@/utils/types';
import Cog6ToothIcon from '@heroicons/react/24/outline/Cog6ToothIcon';
import InboxIcon from '@heroicons/react/24/outline/InboxIcon';
import PaperAirplaneIcon from '@heroicons/react/24/outline/PaperAirplaneIcon';
import PauseIcon from '@heroicons/react/24/outline/PauseIcon';
import PlayIcon from '@heroicons/react/24/outline/PlayIcon';
import SparklesIcon from '@heroicons/react/24/outline/SparklesIcon';
import XMarkIcon from '@heroicons/react/24/outline/XMarkIcon';
import Link from '@/compat/link';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { useAgentSurface } from './agentSurfaceProvider';

const iconButtonClass =
	'flex h-8 w-8 cursor-pointer items-center justify-center rounded-md text-gray-500 hover:bg-gray-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-gray-300 disabled:cursor-not-allowed disabled:opacity-50';

// the scope editor offers workspace content only; roles, grants and other agents stay out of a default agent's reach
const scopeObjectTypes = [
	{ type: 'task', label: 'Tasks' },
	{ type: 'project', label: 'Projects' },
	{ type: 'form', label: 'Forms' },
	{ type: 'form_responses', label: 'Form responses' },
	{ type: 'form_analysis', label: 'Form analysis' },
	{ type: 'calendar_event', label: 'Calendar' },
	{ type: 'workflow', label: 'Workflows' },
	{ type: 'user', label: 'Members' },
	{ type: 'workspace', label: 'Workspace' },
	{ type: 'activity', label: 'Activity' },
];

// levels are the same bitmask as role permissions
const scopeLevels = [
	{ value: 0, label: 'None' },
	{ value: 2, label: 'Read' },
	{ value: 30, label: 'Read and write' },
	{ value: 62, label: 'Full' },
];

const suggestions = ['Summarize my tasks', 'What is on my calendar today?', 'Find my latest form responses'];

export function AgentPanel(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const surface = useAgentSurface();
	const runs = useGetAgentRunsQuery(props.workspaceId, surface.agent?.id, surface.open);
	const undoRun = useUndoRunMutation(props.workspaceId);
	const createAgent = useCreateAgentMutation(props.workspaceId);
	const updateScopes = useUpdateAgentScopesMutation(props.workspaceId);
	const bottomRef = useRef<HTMLDivElement | null>(null);
	const composerRef = useRef<HTMLTextAreaElement | null>(null);
	const { open, closeAgent, messages, streaming, agent } = surface;

	const [settingsOpen, setSettingsOpen] = useState(false);
	const [newAgentName, setNewAgentName] = useState('Assistant');
	const [newApprovalPolicy, setNewApprovalPolicy] = useState('ask');
	const [scopeDraft, setScopeDraft] = useState<Record<string, number>>({});
	const agentDetail = useGetAgentQuery(props.workspaceId, agent?.id, settingsOpen);

	useEffect(() => {
		bottomRef.current?.scrollIntoView({ block: 'end' });
	}, [messages, streaming]);

	// opening the panel moves focus to the composer, closing gives it back
	useEffect(() => {
		if (open) composerRef.current?.focus();
	}, [open]);

	// the panel is not modal, so Escape is handled globally while it is open
	useEffect(() => {
		if (!open) return;
		const onKeyDown = (event: KeyboardEvent) => {
			if (event.key === 'Escape') closeAgent();
		};
		window.addEventListener('keydown', onKeyDown);
		return () => window.removeEventListener('keydown', onKeyDown);
	}, [open, closeAgent]);

	useEffect(() => {
		if (!agentDetail.data) return;
		const draft: Record<string, number> = {};
		for (const scope of agentDetail.data.data.scopes ?? []) draft[scope.object_type] = scope.level;
		setScopeDraft(draft);
	}, [agentDetail.data]);

	if (!open || !surface.canUseAgent) return null;

	const budgetPercent = surface.budget.limit > 0 ? ((surface.budget.used + surface.budget.reserved) / surface.budget.limit) * 100 : 100;
	const noPool = surface.pool.limit <= 0;
	const usageHref = `/app/${props.workspaceId}/usage`;
	const adminHref = `/app/${props.workspaceId}/admin?tab=agents`;

	function createDefaultAgent() {
		createAgent.mutate(
			{
				name: newAgentName.trim() || 'Assistant',
				avatar: '',
				approval_policy: newApprovalPolicy,
				// only scopes the owner holds can be granted; the rest are rejected by the API
				scopes: scopeObjectTypes
					.filter((row) => hasPermission(row.type as PermissionObjectType, PERMISSION_READ))
					.map((row) => ({ object_type: row.type, level: 2 })),
			},
			{
				onSuccess: () => toast.success(t('Agent created')),
				onError: (error) => toast.error(getApiErrorMessage(error)),
			}
		);
	}

	function saveScopes() {
		if (!agent) return;
		const scopes = Object.entries(scopeDraft)
			.filter(([, level]) => level > 0)
			.map(([object_type, level]) => ({ object_type, level }));
		updateScopes.mutate(
			{ agentId: agent.id, scopes },
			{
				onSuccess: () => {
					toast.success(t('Agent scopes updated'));
					setSettingsOpen(false);
				},
				onError: (error) => toast.error(getApiErrorMessage(error)),
			}
		);
	}

	function budgetMessage() {
		if (noPool) return t('The workspace credit pool is empty');
		return t('Budget exhausted');
	}

	return (
		<aside
			aria-label={t('Agent')}
			className='@container flex h-full w-full max-w-md shrink-0 animate-[agentPanelIn_200ms_ease-out] flex-col overflow-hidden border-l border-gray-200 bg-white @max-5xl:fixed @max-5xl:top-12 @max-5xl:right-0 @max-5xl:bottom-0 @max-5xl:z-40 @max-5xl:h-auto @max-5xl:shadow-xl'
		>
			<header className='flex items-center justify-between gap-2 border-b p-3'>
				<div className='flex min-w-0 items-center gap-2'>
					<span className='flex h-8 w-8 items-center justify-center rounded-full bg-gray-100 text-gray-600'>
						<SparklesIcon aria-hidden className='h-5 w-5' />
					</span>
					<div className='min-w-0'>
						<p className='truncate text-sm font-semibold'>{agent?.name ?? t('Agent')}</p>
						<div className='mt-1 flex items-center gap-2'>
							<div className='h-1.5 w-24 overflow-hidden rounded-full bg-gray-200' aria-hidden>
								<div
									className={cn('h-full', budgetPercent >= 100 ? 'bg-red-500' : budgetPercent >= 80 ? 'bg-amber-500' : 'bg-gray-500')}
									style={{ width: `${Math.min(budgetPercent, 100)}%` }}
								/>
							</div>
							<Link href={usageHref} className='text-xs text-gray-500 underline'>
								{Math.round(surface.budget.used + surface.budget.reserved)} / {Math.round(surface.budget.limit)}
							</Link>
						</div>
					</div>
				</div>
				<div className='flex items-center gap-1'>
					<Link href={`/app/${props.workspaceId}/approvals`} aria-label={t('Approvals')} title={t('Approvals')} className={iconButtonClass}>
						<InboxIcon aria-hidden className='h-5 w-5' />
					</Link>
					{agent ? (
						<button
							type='button'
							onClick={() => setSettingsOpen((previous) => !previous)}
							aria-label={t('Agent settings')}
							aria-expanded={settingsOpen}
							className={iconButtonClass}
						>
							<Cog6ToothIcon aria-hidden className='h-5 w-5' />
						</button>
					) : null}
					{agent ? (
						<button
							type='button'
							onClick={surface.toggleAgentStatus}
							disabled={surface.statusPending}
							aria-label={agent.status === 'active' ? t('Pause') : t('Resume')}
							className={iconButtonClass}
						>
							{agent.status === 'active' ? <PauseIcon aria-hidden className='h-5 w-5' /> : <PlayIcon aria-hidden className='h-5 w-5' />}
						</button>
					) : null}
					<button type='button' onClick={surface.closeAgent} aria-label={t('Close')} className={iconButtonClass}>
						<XMarkIcon aria-hidden className='h-5 w-5' />
					</button>
				</div>
			</header>

			{settingsOpen && agent ? (
				<section className='border-b p-3' aria-label={t('Agent settings')}>
					<p className='text-xs text-gray-500'>{t('What this agent may do. It never exceeds your own permissions.')}</p>
					{agentDetail.isPending ? <p className='mt-2 text-sm text-gray-500'>{t('Loading')}…</p> : null}
					<ul className='mt-2 flex max-h-56 flex-col gap-1 overflow-y-auto'>
						{scopeObjectTypes.map((row) => (
							<li key={row.type} className='flex items-center justify-between gap-2 text-xs'>
								<span className='text-gray-700'>{t(row.label)}</span>
								<select
									aria-label={t(row.label)}
									value={scopeDraft[row.type] ?? 0}
									onChange={(event) => setScopeDraft((previous) => ({ ...previous, [row.type]: Number(event.target.value) }))}
									className='rounded-md border border-gray-300 px-1.5 py-1 text-xs outline-none focus:border-gray-400'
								>
									{scopeLevels.map((level) => (
										<option key={level.value} value={level.value}>
											{t(level.label)}
										</option>
									))}
								</select>
							</li>
						))}
					</ul>
					<div className='mt-2 flex justify-end gap-2'>
						<button
							type='button'
							onClick={() => setSettingsOpen(false)}
							className='cursor-pointer rounded-md border border-gray-300 px-2.5 py-1.5 text-xs font-semibold text-gray-700 hover:bg-gray-50'
						>
							{t('Cancel')}
						</button>
						<button
							type='button'
							onClick={saveScopes}
							disabled={updateScopes.isPending}
							className='cursor-pointer rounded-md bg-gray-900 px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-gray-700 disabled:cursor-not-allowed disabled:opacity-50'
						>
							{t('Save')}
						</button>
					</div>
				</section>
			) : null}

			{agent ? (
				<details className='border-b px-3 py-2'>
					<summary className='cursor-pointer text-xs text-gray-500'>{t('Recent runs')}</summary>
					<ul className='mt-2 flex max-h-40 flex-col gap-1 overflow-y-auto'>
						{(runs.data?.data ?? []).slice(0, 10).map((run) => (
							<li key={run.id} className='flex items-center justify-between gap-2 text-xs'>
								<button
									type='button'
									onClick={() => surface.resumeRun(run.id)}
									className='min-w-0 flex-1 cursor-pointer truncate text-start text-gray-600 hover:underline'
								>
									{run.prompt}
								</button>
								<span className='shrink-0 text-gray-400'>{run.status}</span>
								{run.status === 'success' ? (
									<button
										type='button'
										disabled={undoRun.isPending}
										onClick={() => undoRun.mutate(run.id)}
										className='shrink-0 cursor-pointer rounded border border-gray-300 px-1.5 py-0.5 font-semibold text-gray-700 hover:bg-gray-50 disabled:opacity-50'
									>
										{t('Undo all')}
									</button>
								) : null}
							</li>
						))}
					</ul>
				</details>
			) : null}

			{surface.usageLoaded && surface.budgetExhausted ? (
				<p className='border-b bg-amber-50 px-3 py-2 text-xs text-amber-800'>
					{budgetMessage()} ·{' '}
					{surface.isManager ? (
						<>
							{noPool ? (
								<Link href={adminHref} className='underline'>
									{t('Set up agents')}
								</Link>
							) : (
								<Link href={usageHref} className='underline'>
									{t('Manage budget')}
								</Link>
							)}
						</>
					) : (
						<>
							{t('Ask your admin for more budget')} ·{' '}
							<Link href={usageHref} className='underline'>
								{t('Request more')}
							</Link>
						</>
					)}
				</p>
			) : surface.budgetWarning ? (
				<p className='border-b bg-amber-50 px-3 py-2 text-xs text-amber-800'>
					{t('You have used 80% of your agent budget')} ·{' '}
					<Link href={usageHref} className='underline'>
						{t('View usage')}
					</Link>
				</p>
			) : null}

			<div className='flex-1 overflow-y-auto p-3' aria-live='polite'>
				{surface.agentsLoading ? <p className='text-sm text-gray-500'>{t('Loading')}…</p> : null}

				{!surface.agentsLoading && !agent ? (
					<div className='rounded-lg border border-dashed p-4 text-sm text-gray-500'>
						<p className='font-medium text-gray-700'>{t('No agent yet')}</p>
						<p className='mt-1'>{t('An agent is not set up for you yet.')}</p>
						<div className='mt-3 flex flex-col gap-2'>
							<input
								value={newAgentName}
								onChange={(event) => setNewAgentName(event.target.value)}
								aria-label={t('Agent name')}
								placeholder={t('Agent name')}
								className='rounded-md border border-gray-300 px-2 py-1.5 text-sm outline-none focus:border-gray-400'
							/>
							<select
								value={newApprovalPolicy}
								onChange={(event) => setNewApprovalPolicy(event.target.value)}
								aria-label={t('Approval policy')}
								className='rounded-md border border-gray-300 px-2 py-1.5 text-sm outline-none focus:border-gray-400'
							>
								<option value='ask'>{t('Ask before changes')}</option>
								<option value='act_within_scope'>{t('Act within scope')}</option>
								<option value='read_only'>{t('Read only')}</option>
							</select>
							<button
								type='button'
								onClick={createDefaultAgent}
								disabled={createAgent.isPending}
								className='cursor-pointer rounded-md bg-gray-900 px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-gray-700 disabled:cursor-not-allowed disabled:opacity-50'
							>
								{t('Create agent')}
							</button>
						</div>
					</div>
				) : null}

				{surface.messages.length === 0 && agent ? (
					<div className='flex flex-col gap-2'>
						<p className='text-sm text-gray-500'>{t('Ask a question or describe a task')}</p>
						<div className='flex flex-wrap gap-2'>
							{suggestions.map((suggestion) => (
								<button
									key={suggestion}
									type='button'
									onClick={() => surface.setPrompt(suggestion)}
									className='cursor-pointer rounded-full border border-gray-300 px-2.5 py-1 text-xs text-gray-600 hover:bg-gray-50'
								>
									{t(suggestion)}
								</button>
							))}
						</div>
					</div>
				) : null}

				<ul className='flex flex-col gap-2'>
					{surface.messages.map((message) => (
						<li
							key={message.id}
							className={cn(
								'text-sm',
								message.role === 'user' && 'ms-auto max-w-[85%] rounded-lg bg-gray-100 px-3 py-2',
								message.role === 'assistant' && 'max-w-[95%] whitespace-pre-wrap text-gray-800',
								message.role === 'tool' && 'text-xs text-gray-500',
								message.role === 'error' && 'text-red-600'
							)}
						>
							{message.role === 'tool' ? (
								<span>
									<span className='font-medium'>{message.toolName}</span>
									{message.text ? ` → ${message.text}` : null}
									{message.approvalId ? (
										<>
											{' · '}
											<Link href={`/app/${props.workspaceId}/approvals`} className='underline'>
												{t('Review approval')}
											</Link>
										</>
									) : null}
								</span>
							) : (
								message.text
							)}
						</li>
					))}
				</ul>

				{surface.streaming ? <p className='mt-2 text-xs text-gray-400'>{t('Thinking')}…</p> : null}
				<div ref={bottomRef} />
			</div>

			<form
				onSubmit={(event) => {
					event.preventDefault();
					void surface.sendPrompt();
				}}
				className='flex items-end gap-2 border-t p-3'
			>
				<textarea
					ref={composerRef}
					rows={2}
					value={surface.prompt}
					onChange={(event) => surface.setPrompt(event.target.value)}
					onKeyDown={(event) => {
						if (event.key === 'Enter' && !event.shiftKey) {
							event.preventDefault();
							void surface.sendPrompt();
						}
					}}
					placeholder={t('Ask a question or describe a task')}
					aria-label={t('Ask a question or describe a task')}
					disabled={!agent || surface.budgetExhausted}
					className='min-h-10 flex-1 resize-none rounded-md border border-gray-300 px-2 py-1.5 text-sm outline-none focus:border-gray-400 disabled:bg-gray-50'
				/>
				<button
					type='submit'
					disabled={!agent || surface.streaming || !surface.prompt.trim() || surface.budgetExhausted}
					aria-label={t('Send')}
					className='flex h-9 w-9 cursor-pointer items-center justify-center rounded-md bg-gray-900 text-white hover:bg-gray-700 disabled:cursor-not-allowed disabled:opacity-40'
				>
					<PaperAirplaneIcon aria-hidden className='h-4 w-4' />
				</button>
			</form>
		</aside>
	);
}
