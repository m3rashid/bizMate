'use client';

import { useDecideApprovalMutation, useGetApprovalCardsQuery, useGetApprovalDetailQuery, useUndoActionMutation } from '@/api/agents/client';
import { EmptyState } from '@/components/lib/emptyState';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { usePermission } from '@/hooks/permission';
import { ApprovalCard } from '@/utils/types';
import { PERMISSION_READ } from '@/utils/constants';
import { cn } from '@/utils/helpers';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { DiffView } from './diffView';

const buttonClass =
	'inline-flex cursor-pointer items-center justify-center rounded-md px-2.5 py-1.5 text-xs font-semibold shadow-xs focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 disabled:cursor-not-allowed disabled:opacity-50';

function ApprovalDetailPanel(props: { workspaceId: string; approvalId: string; onApprove: (input: unknown) => void }) {
	const { t } = useTranslation();
	const { data, isPending } = useGetApprovalDetailQuery(props.workspaceId, props.approvalId);
	const [edited, setEdited] = useState<string | null>(null);

	if (isPending) return <p className='mt-3 text-xs text-gray-500'>{t('Loading')}…</p>;
	const detail = data?.data;
	if (!detail) return null;

	const value = edited ?? JSON.stringify(detail.action.input, null, 2);

	function approveEdited() {
		try {
			props.onApprove(JSON.parse(value));
		} catch {
			toast.error(t('Invalid JSON'));
		}
	}

	return (
		<div className='mt-3 rounded-md bg-gray-50 p-3'>
			<p className='text-xs text-gray-500'>
				{t('Waiting for approval')} · {detail.agent.name}
			</p>
			<DiffView diff={detail.action.diff} />
			<details className='mt-2' open>
				<summary className='cursor-pointer text-xs text-gray-500'>{t('Edit input')}</summary>
				<textarea
					value={value}
					onChange={(event) => setEdited(event.target.value)}
					rows={8}
					className='mt-1 w-full rounded border border-gray-300 bg-white p-2 font-mono text-[11px] text-gray-700'
				/>
				<button
					type='button'
					onClick={approveEdited}
					className={cn(buttonClass, 'mt-2 bg-gray-900 text-white hover:bg-gray-700')}
				>
					{t('Approve with edits')}
				</button>
			</details>
		</div>
	);
}

export function ApprovalInbox(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const [expanded, setExpanded] = useState<string | null>(null);

	const { data, isPending } = useGetApprovalCardsQuery(props.workspaceId);
	const decide = useDecideApprovalMutation(props.workspaceId);
	const undo = useUndoActionMutation(props.workspaceId);

	if (!hasPermission('agent', PERMISSION_READ)) return <UnAuthorizedPage />;

	const cards = data?.data ?? [];

	function decideApproval(card: ApprovalCard, decision: 'approve' | 'reject', input?: unknown) {
		decide.mutate(
			{ approvalId: card.approval_id, decision, input },
			{
				onSuccess: () => {
					if (decision === 'approve') {
						toast.success(t('Approved'), {
							action: {
								label: t('Undo'),
								onClick: () =>
									undo.mutate(card.action_id, {
										onSuccess: () => toast.success(t('Undo requested')),
									}),
							},
						});
					} else {
						toast.success(t('Rejected'));
					}
				},
			}
		);
	}

	return (
		<div className='flex flex-col gap-4'>
			<div>
				<h1 className='text-2xl leading-6 font-semibold text-gray-900'>{t('Approvals')}</h1>
				<p className='mt-2 text-sm text-gray-700'>{t('Changes your agents want to make, waiting for your decision')}</p>
			</div>

			{isPending ? <p className='text-sm text-gray-500'>{t('Loading')}…</p> : null}

			{!isPending && cards.length === 0 ? (
				<EmptyState title={t('No pending approvals')} description={t('Your agents have nothing waiting for a decision.')} />
			) : null}

			<div className='flex flex-col gap-3'>
				{cards.map((card) => (
					<article
						key={card.approval_id}
						tabIndex={0}
						aria-keyshortcuts='a r'
						onKeyDown={(event) => {
							if (event.target !== event.currentTarget) return;
							if (event.key === 'a') {
								event.preventDefault();
								decideApproval(card, 'approve');
							}
							if (event.key === 'r') {
								event.preventDefault();
								decideApproval(card, 'reject');
							}
						}}
						className='rounded-lg border border-gray-200 p-3 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-gray-400'
					>
						<div className='flex flex-wrap items-start justify-between gap-2'>
							<div className='min-w-0'>
								<p className='text-sm font-medium text-gray-900'>
									{card.agent_name} · {card.tool_name}
								</p>
								<p className='mt-1 line-clamp-2 text-xs text-gray-500'>{card.prompt}</p>
								<p className='mt-1 text-[11px] text-gray-400'>
									{t('Owner')}: {String(card.owner_id).slice(0, 8)} · {t('Press a to approve, r to reject')}
								</p>
							</div>
							<span
								className={cn(
									'rounded-full px-2 py-0.5 text-[11px] font-semibold',
									card.risk === 'high' ? 'bg-red-50 text-red-700' : 'bg-amber-50 text-amber-700'
								)}
							>
								{card.risk === 'high' ? t('High risk') : t('Low risk')}
							</span>
						</div>

						<div className='mt-3 flex flex-wrap items-center gap-2'>
							<button
								type='button'
								onClick={() => decideApproval(card, 'approve')}
								disabled={decide.isPending}
								className={cn(buttonClass, 'bg-gray-900 text-white hover:bg-gray-700')}
							>
								{t('Approve')}
							</button>
							<button
								type='button'
								onClick={() => decideApproval(card, 'reject')}
								disabled={decide.isPending}
								className={cn(buttonClass, 'border border-gray-300 text-gray-700 hover:bg-gray-50')}
							>
								{t('Reject')}
							</button>
							<button
								type='button'
								onClick={() => setExpanded(expanded === card.approval_id ? null : card.approval_id)}
								className={cn(buttonClass, 'text-gray-500 hover:bg-gray-50')}
							>
								{expanded === card.approval_id ? t('Hide details') : t('Review')}
							</button>
						</div>

						{expanded === card.approval_id ? (
							<ApprovalDetailPanel
								workspaceId={props.workspaceId}
								approvalId={card.approval_id}
								onApprove={(input) => decideApproval(card, 'approve', input)}
							/>
						) : null}
					</article>
				))}
			</div>
		</div>
	);
}
