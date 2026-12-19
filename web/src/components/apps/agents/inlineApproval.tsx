'use client';

import { useDecideApprovalMutation, useGetApprovalDetailQuery } from '@/api/agents/client';
import { getApiErrorMessage } from '@/api/config';
import { cn } from '@/utils/helpers';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { DiffView } from './diffView';

const buttonClass =
	'inline-flex cursor-pointer items-center justify-center rounded-md px-2.5 py-1.5 text-xs font-semibold shadow-xs focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 disabled:cursor-not-allowed disabled:opacity-50';

// InlineApproval asks the decision inside the agent transcript, where the proposal was made.
export function InlineApproval(props: { workspaceId: string; approvalId: string; status: 'pending' | 'approved' | 'rejected' | 'canceled' }) {
	const { t } = useTranslation();
	const { data, isPending } = useGetApprovalDetailQuery(props.workspaceId, props.approvalId);
	const decide = useDecideApprovalMutation(props.workspaceId);
	const [edited, setEdited] = useState<string | null>(null);
	const [decided, setDecided] = useState<'approved' | 'rejected' | null>(null);

	const detail = data?.data;
	// the event state wins over the component's optimism, and the server detail covers a decision made elsewhere
	const status = decided ?? (detail && detail.approval.status !== 'pending' ? detail.approval.status : props.status);
	const settled = status === 'pending' ? null : status;

	function decideApproval(decision: 'approve' | 'reject', input?: unknown) {
		decide.mutate(
			{ approvalId: props.approvalId, decision, input },
			{
				onSuccess: () => {
					setDecided(decision === 'approve' ? 'approved' : 'rejected');
					toast.success(decision === 'approve' ? t('Approved') : t('Rejected'));
				},
				onError: (error) => toast.error(getApiErrorMessage(error)),
			}
		);
	}

	function approveEdited() {
		try {
			decideApproval('approve', JSON.parse(edited ?? ''));
		} catch {
			toast.error(t('Invalid JSON'));
		}
	}

	return (
		<div className='mt-1 rounded-md border border-amber-200 bg-amber-50 p-2'>
			<p className='text-xs font-medium text-amber-800'>
				{settled
					? settled === 'approved'
						? t('Approved')
						: settled === 'rejected'
							? t('Rejected')
							: t('This approval is no longer pending')
					: t('Approval needed')}
				{detail ? ` · ${detail.action.tool_name}` : ''}
			</p>
			{isPending ? <p className='mt-1 text-xs text-gray-500'>{t('Loading')}…</p> : null}
			{detail ? (
				<>
					<DiffView diff={detail.action.diff} />
					{settled ? null : (
						<>
							<div className='mt-2 flex flex-wrap items-center gap-2'>
								<button
									type='button'
									onClick={() => decideApproval('approve')}
									disabled={decide.isPending}
									className={cn(buttonClass, 'bg-gray-900 text-white hover:bg-gray-700')}
								>
									{t('Approve')}
								</button>
								<button
									type='button'
									onClick={() => decideApproval('reject')}
									disabled={decide.isPending}
									className={cn(buttonClass, 'border border-gray-300 bg-white text-gray-700 hover:bg-gray-50')}
								>
									{t('Reject')}
								</button>
							</div>
							<details className='mt-2'>
								<summary className='cursor-pointer text-xs text-gray-500'>{t('Edit input')}</summary>
								<textarea
									value={edited ?? JSON.stringify(detail.action.input, null, 2)}
									onChange={(event) => setEdited(event.target.value)}
									rows={6}
									className='mt-1 w-full rounded border border-gray-300 bg-white p-2 font-mono text-[11px] text-gray-700'
								/>
								<button
									type='button'
									onClick={approveEdited}
									disabled={decide.isPending || edited === null}
									className={cn(buttonClass, 'mt-1 bg-gray-900 text-white hover:bg-gray-700')}
								>
									{t('Approve with edits')}
								</button>
							</details>
						</>
					)}
				</>
			) : null}
		</div>
	);
}
