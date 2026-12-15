'use client';

import { useGetAgentRunsQuery, useUndoRunMutation } from '@/api/agents/client';
import { cn } from '@/utils/helpers';
import InboxIcon from '@heroicons/react/24/outline/InboxIcon';
import PaperAirplaneIcon from '@heroicons/react/24/outline/PaperAirplaneIcon';
import PauseIcon from '@heroicons/react/24/outline/PauseIcon';
import PlayIcon from '@heroicons/react/24/outline/PlayIcon';
import SparklesIcon from '@heroicons/react/24/outline/SparklesIcon';
import XMarkIcon from '@heroicons/react/24/outline/XMarkIcon';
import { Link } from 'next-view-transitions';
import { useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { useAgentSurface } from './agentSurfaceProvider';

const iconButtonClass =
	'flex h-8 w-8 cursor-pointer items-center justify-center rounded-md text-gray-500 hover:bg-gray-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-gray-300 disabled:cursor-not-allowed disabled:opacity-50';

export function AgentPanel(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const surface = useAgentSurface();
	const runs = useGetAgentRunsQuery(props.workspaceId, surface.agent?.id);
	const undoRun = useUndoRunMutation(props.workspaceId);
	const bottomRef = useRef<HTMLDivElement | null>(null);
	const composerRef = useRef<HTMLTextAreaElement | null>(null);
	const { open, closeAgent, messages, streaming } = surface;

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

	if (!open || !surface.canUseAgent) return null;

	const agent = surface.agent;
	const budgetPercent = surface.budget.limit > 0 ? ((surface.budget.used + surface.budget.reserved) / surface.budget.limit) * 100 : 100;

	return (
		<aside
			aria-label={t('Agent')}
			className='fixed top-12 right-0 bottom-0 z-40 flex w-full max-w-md flex-col border-l border-gray-200 bg-white shadow-xl'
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
							<Link href={`/app/${props.workspaceId}/usage`} className='text-xs text-gray-500 underline'>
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

			{agent ? (
				<details className='border-b px-3 py-2'>
					<summary className='cursor-pointer text-xs text-gray-500'>{t('Recent runs')}</summary>
					<ul className='mt-2 flex max-h-40 flex-col gap-1 overflow-y-auto'>
						{(runs.data?.data ?? []).slice(0, 10).map((run) => (
							<li key={run.id} className='flex items-center justify-between gap-2 text-xs'>
								<span className='min-w-0 flex-1 truncate text-gray-600'>{run.prompt}</span>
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

			{surface.budgetExhausted ? (
				<p className='border-b bg-amber-50 px-3 py-2 text-xs text-amber-800'>
					{surface.budget.limit <= 0 ? t('No budget set') : t('Budget exhausted')} · {t('Ask your admin for more budget')} ·{' '}
					<Link href={`/app/${props.workspaceId}/usage`} className='underline'>
						{t('Request more')}
					</Link>
				</p>
			) : surface.budgetWarning ? (
				<p className='border-b bg-amber-50 px-3 py-2 text-xs text-amber-800'>
					{t('You have used 80% of your agent budget')} ·{' '}
					<Link href={`/app/${props.workspaceId}/usage`} className='underline'>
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
					</div>
				) : null}

				{surface.messages.length === 0 && agent ? <p className='text-sm text-gray-500'>{t('Ask a question or describe a task')}</p> : null}

				<ul className='flex flex-col gap-2'>
					{surface.messages.map((message) => (
						<li
							key={message.id}
							className={cn(
								'text-sm',
								message.role === 'user' && 'ml-auto max-w-[85%] rounded-lg bg-gray-100 px-3 py-2',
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
