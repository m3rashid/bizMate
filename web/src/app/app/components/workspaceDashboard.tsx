'use client';

import { useGetWorkspaceDashboardData } from '@/api/dashboard/client';
import { PropsWithChildren } from 'react';
import Link from 'next/link';
import { useTranslation } from 'react-i18next';

function DataCard(props: PropsWithChildren<{ title: string; description: string }>) {
	return (
		<div className='hover:ring-primary relative h-min w-full rounded-lg px-4 py-3 shadow-xs ring-1 ring-gray-100 select-none sm:w-max sm:min-w-72'>
			<h3 className='mb-3 flex items-center gap-2 text-base font-semibold'>{props.title}</h3>
			{props.children}
			<p className='text-disabled mt-3 text-sm'>{props.description}</p>
		</div>
	);
}

export function WorkspaceDashboard(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const { data, isPending } = useGetWorkspaceDashboardData(props.workspaceId);

	if (isPending || !data?.data) return null;
	const tasks = data.data.tasks ?? { open: 0, dueThisWeek: 0, overdue: 0, thisWeek: [] };
	const hasForm = data.data.form.active + data.data.form.inactive > 0;
	const getStartedSteps = [
		!hasForm && { href: `/app/${props.workspaceId}/forms`, label: t('Create your first form') },
		data.data.users <= 1 && { href: `/app/${props.workspaceId}/hr?tab=invitations`, label: t('Invite your team') },
		tasks.open === 0 && { href: `/app/${props.workspaceId}/tasks`, label: t('Create a task') },
	].filter((step): step is { href: string; label: string } => !!step);
	return (
		<div className='mt-4 mb-8 py-2'>
			{getStartedSteps.length > 0 ? (
				<div className='mb-4 rounded-lg p-4 shadow-xs ring-1 ring-gray-100'>
					<h2 className='text-lg font-semibold'>{t('Get started')}</h2>
					<p className='text-disabled mt-1 text-sm'>{t('A few quick steps to make this workspace yours')}</p>
					<div className='mt-4 flex flex-wrap gap-3'>
						{getStartedSteps.map((step) => (
							<GettingStartedLink key={step.href} href={step.href} label={step.label} />
						))}
					</div>
				</div>
			) : null}
			<div className='flex flex-wrap gap-4'>
				<DataCard title={t('Forms')} description={t('View your active/inactive forms')}>
					<div className='flex items-center justify-between gap-2'>
						<div className='flex items-baseline gap-2'>
							<div className='text-success text-3xl font-semibold'>{data.data.form.active}</div>
							<div className='text-disabled'>{t('Active')}</div>
						</div>

						<div className='flex items-baseline gap-2'>
							<div className='text-danger text-3xl font-semibold'>{data.data.form.inactive}</div>
							<div className='text-disabled'>{t('Inactive')}</div>
						</div>
					</div>
				</DataCard>

				<DataCard title={t('Members')} description={t('Number of members in the workspace')}>
					<div className='text-center text-3xl font-semibold'>{data.data.users}</div>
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
									className='hover:text-primary truncate text-xs underline'
								>
									{task.title}
								</Link>
							))}
						</div>
					) : null}
				</DataCard>
			</div>
		</div>
	);
}

function GettingStartedLink(props: { href: string; label: string }) {
	return (
		<Link href={props.href} className='bg-primaryLight text-primaryDark hover:bg-primary rounded-lg px-4 py-3 text-sm font-medium hover:text-white'>
			{props.label}
		</Link>
	);
}

function FunnelStep(props: { label: string; value: number | string }) {
	return (
		<div className='flex flex-col items-center'>
			<div className='text-2xl font-semibold'>{props.value}</div>
			<div className='text-disabled text-xs'>{props.label}</div>
		</div>
	);
}
