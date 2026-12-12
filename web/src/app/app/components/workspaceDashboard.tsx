'use client';

import { useGetWorkspaceDashboardData } from '@/api/dashboard/client';
import { PropsWithChildren } from 'react';
import Link from 'next/link';
import { useTranslation } from 'react-i18next';

function DataCard(props: PropsWithChildren<{ title: string; description: string }>) {
	return (
		<div className='relative h-min w-full select-none rounded-lg px-4 py-3 shadow-sm ring-1 ring-gray-100 hover:ring-primary sm:w-max sm:min-w-72'>
			<h3 className='mb-3 flex items-center gap-2 text-base font-semibold'>
				<span aria-hidden className='h-2 w-2 rounded-full bg-workspace ring-1 ring-inset ring-black/10' />
				{props.title}
			</h3>
			{props.children}
			<p className='mt-3 text-sm text-disabled'>{props.description}</p>
		</div>
	);
}

export function WorkspaceDashboard(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const { data, isPending } = useGetWorkspaceDashboardData(props.workspaceId);

	if (isPending || !data?.data) return null;
	const tasks = data.data.tasks ?? { open: 0, dueThisWeek: 0, overdue: 0, thisWeek: [] };
	return (
		<div className='mb-8 mt-4 py-2'>
			<div className='flex flex-wrap gap-4'>
				<DataCard title={t('Forms')} description={t('View your active/inactive forms')}>
					<div className='flex items-center justify-between gap-2'>
						<div className='flex items-baseline gap-2'>
							<div className='text-3xl font-semibold text-success'>{data.data.form.active}</div>
							<div className='text-disabled'>{t('Active')}</div>
						</div>

						<div className='flex items-baseline gap-2'>
							<div className='text-3xl font-semibold text-danger'>{data.data.form.inactive}</div>
							<div className='text-disabled'>{t('Inactive')}</div>
						</div>
					</div>
				</DataCard>

				<DataCard title={t('Members')} description={t('Number of members in the workspace')}>
					<div className='text-center text-3xl font-semibold'>{data.data.users}</div>
				</DataCard>

				<DataCard title={t('Activation')} description={t('How your workspace is progressing')}>
					<div className='flex items-center justify-between gap-4'>
						<FunnelStep label={t('Members')} value={data.data.activation.members} />
						<FunnelStep label={t('Pending invitations')} value={data.data.activation.pendingInvites} />
						<FunnelStep label={t('Forms')} value={data.data.activation.forms} />
						<FunnelStep label={t('Responses')} value={data.data.activation.responses} />
					</div>
				</DataCard>

				<DataCard title={t('My tasks')} description={t('Your work this week')}>
					<div className='flex items-center justify-between gap-4'>
						<FunnelStep label={t('Open')} value={tasks.open} />
						<FunnelStep label={t('Due this week')} value={tasks.dueThisWeek} />
						<FunnelStep label={t('Overdue')} value={tasks.overdue} />
					</div>
					{tasks.thisWeek.length > 0 ? (
						<div className='mt-3 flex flex-col gap-1'>
							{tasks.thisWeek.map((task) => (
								<Link
									key={task.id}
									href={`/app/${props.workspaceId}/tasks?task=${task.id}`}
									className='truncate text-xs underline hover:text-primary'
								>
									{task.title}
								</Link>
							))}
						</div>
					) : null}
				</DataCard>

				<DataCard title={t('Loop health')} description={t('How responses flow back to you')}>
					<div className='flex items-center justify-between gap-4'>
						<FunnelStep label={t('Viewed within 24h')} value={`${data.data.loop.viewRate}%`} />
						<FunnelStep label={t('Time to first response')} value={formatDuration(data.data.loop.avgTimeToFirstResponseSeconds)} />
						<FunnelStep label={t('Acted on')} value={`${data.data.loop.actedOnRate}%`} />
					</div>
				</DataCard>
			</div>
		</div>
	);
}

function formatDuration(seconds: number | null): string {
	if (seconds === null) return '-';
	if (seconds < 60) return `${seconds}s`;
	const minutes = Math.floor(seconds / 60);
	if (minutes < 60) return `${minutes}m`;
	return `${Math.floor(minutes / 60)}h ${minutes % 60}m`;
}

function FunnelStep(props: { label: string; value: number | string }) {
	return (
		<div className='flex flex-col items-center'>
			<div className='text-2xl font-semibold'>{props.value}</div>
			<div className='text-xs text-disabled'>{props.label}</div>
		</div>
	);
}
