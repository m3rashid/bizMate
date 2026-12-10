'use client';

import { useGetWorkflowRuns, useRetryWorkflowRunMutation } from '@/api/workflows/client';
import { Button } from '@/components/lib/button';
import { Drawer } from '@/components/lib/drawer';
import { PageLoader } from '@/components/lib/loaders';
import { Pagination } from '@/components/lib/pagination';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { WorkflowRun } from '@/utils/types';
import { cn } from '@/utils/helpers';
import ArrowPathIcon from '@heroicons/react/24/outline/ArrowPathIcon';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useFormatDateTime } from '@/hooks/dateLocale';

export function WorkflowRunHistory(props: { open: boolean; setOpen: (open: boolean) => void; workspaceId: string; workflowId?: string }) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const [page, setPage] = useState(1);
	const [status, setStatus] = useState('');
	const [expanded, setExpanded] = useState<string | null>(null);
	const { data, isPending } = useGetWorkflowRuns(props.workspaceId, {
		workflowId: props.workflowId,
		status: status || undefined,
		page,
		limit: 20,
	});
	const { mutate: retryRun, isPending: retrying } = useRetryWorkflowRunMutation(props.workspaceId);

	const result = data?.data;

	return (
		<Drawer open={props.open} setOpen={props.setOpen} from='right' title={t('Run history')} className='w-full max-w-2xl'>
			<div className='flex h-full flex-col gap-4 p-4'>
				<SingleSelectInput
					name='status'
					label={t('Status')}
					value={status}
					options={[
						{ value: '', label: t('All') },
						{ value: 'success', label: t('Success') },
						{ value: 'failed', label: t('Failed') },
						{ value: 'waiting', label: t('Waiting') },
						{ value: 'running', label: t('Running') },
						{ value: 'skipped', label: t('Skipped') },
					]}
					onChange={(value) => {
						setStatus(value);
						setPage(1);
					}}
				/>

				{isPending ? (
					<PageLoader />
				) : (
					<div className='flex flex-1 flex-col gap-2 overflow-y-auto'>
						{(result?.docs ?? []).length === 0 ? <p className='text-sm text-disabled'>{t('No runs yet.')}</p> : null}
						{(result?.docs ?? []).map((run) => (
							<RunRow
								key={run.id}
								run={run}
								open={expanded === run.id}
								onToggle={() => setExpanded((prev) => (prev === run.id ? null : run.id))}
								onRetry={() => retryRun(run.id)}
								retrying={retrying}
								formatDateTime={formatDateTime}
							/>
						))}
					</div>
				)}

				{result ? (
					<Pagination
						page={result.page}
						count={result.count}
						limit={result.limit}
						totalDocs={result.totalDocs}
						hasNextPage={result.hasNextPage}
						hasPreviousPage={result.hasPreviousPage}
						onNextClick={() => setPage((prev) => prev + 1)}
						onPreviousClick={() => setPage((prev) => Math.max(1, prev - 1))}
					/>
				) : null}
			</div>
		</Drawer>
	);
}

function RunRow(props: {
	run: WorkflowRun;
	open: boolean;
	onToggle: () => void;
	onRetry: () => void;
	retrying: boolean;
	formatDateTime: (value: string | Date) => string;
}) {
	const { t } = useTranslation();
	const run = props.run;
	const finished = ['success', 'failed', 'skipped'].includes(run.status);

	return (
		<div className='rounded-md border border-cardBorder p-3'>
			<button type='button' className='flex w-full flex-wrap items-center justify-between gap-2 text-left' onClick={props.onToggle}>
				<span className='flex items-center gap-2'>
					<span className={cn('rounded px-2 py-0.5 text-xs font-medium capitalize', statusClassName(run.status))}>{t(capitalize(run.status))}</span>
					<span className='text-sm'>{run.trigger_type}</span>
				</span>
				<span className='text-xs text-disabled'>{props.formatDateTime(run.created_at)}</span>
			</button>

			{props.open ? (
				<div className='mt-3 flex flex-col gap-3 text-sm'>
					{run.error ? <div className='text-danger'>{run.error}</div> : null}

					<div>
						<div className='mb-1 font-medium'>{t('Trigger data')}</div>
						<pre className='max-h-40 overflow-auto rounded bg-secondary/10 p-2 text-xs'>{JSON.stringify(run.trigger_payload, null, 2)}</pre>
					</div>

					<div>
						<div className='mb-1 font-medium'>{t('Actions')}</div>
						{(run.action_log ?? []).length === 0 ? <p className='text-xs text-disabled'>{t('No actions ran.')}</p> : null}
						<div className='flex flex-col gap-2'>
							{(run.action_log ?? []).map((entry, index) => (
								<div key={index} className='rounded bg-secondary/10 p-2'>
									<div className='flex items-center justify-between gap-2'>
										<span className='font-medium'>
											{index + 1}. {entry.type}
										</span>
										<span className={cn('text-xs capitalize', entry.status === 'failed' ? 'text-danger' : entry.status === 'waiting' ? 'text-warning' : 'text-success')}>{entry.status}</span>
									</div>
									{entry.error ? <div className='mt-1 text-xs text-danger'>{entry.error}</div> : null}
									{entry.output ? <pre className='mt-1 overflow-x-auto text-xs text-disabled'>{JSON.stringify(entry.output, null, 2)}</pre> : null}
								</div>
							))}
						</div>
					</div>

					{finished ? (
						<Button type='button' variant='simple' size='small' disabled={props.retrying} onClick={props.onRetry} LeftIcon={<ArrowPathIcon className='h-4 w-4' />}>
							{t('Retry run')}
						</Button>
					) : null}
				</div>
			) : null}
		</div>
	);
}

function capitalize(value: string) {
	return value.charAt(0).toUpperCase() + value.slice(1);
}

function statusClassName(status: string) {
	switch (status) {
		case 'success':
			return 'bg-success/10 text-success';
		case 'failed':
			return 'bg-danger/10 text-danger';
		case 'waiting':
		case 'running':
		case 'queued':
			return 'bg-warning/10 text-warning';
		default:
			return 'bg-secondary/10 text-disabled';
	}
}
