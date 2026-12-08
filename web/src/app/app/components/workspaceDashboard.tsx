'use client';

import { useGetWorkspaceDashboardData } from '@/api/dashboard/client';
import { PropsWithChildren } from 'react';
import { useTranslation } from 'react-i18next';

function DataCard(props: PropsWithChildren<{ title: string; description: string }>) {
	return (
		<div className='relative h-min w-full select-none rounded-lg px-6 py-4 shadow-lg ring-2 ring-gray-100 hover:ring-primary sm:w-max sm:min-w-72'>
			<h3 className='text-md mb-4 font-semibold'>{props.title}</h3>
			{props.children}
			<p className='mt-4 text-sm text-disabled'>{props.description}</p>
		</div>
	);
}

export function WorkspaceDashboard(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const { data, isPending } = useGetWorkspaceDashboardData(props.workspaceId);

	if (isPending || !data?.data) return null;
	return (
		<div className='mx-auto mb-8 mt-4 max-w-7xl px-6 py-2 lg:px-8'>
			<div className='flex flex-wrap gap-4'>
				<DataCard title={t('Forms')} description={t('View your active/inactive forms')}>
					<div className='flex items-center justify-between gap-2'>
						<div className='flex items-baseline gap-2'>
							<div className='text-4xl font-semibold text-success'>{data.data.form.active}</div>
							<div className='text-disabled'>{t('Active')}</div>
						</div>

						<div className='flex items-baseline gap-2'>
							<div className='text-4xl font-semibold text-danger'>{data.data.form.inactive}</div>
							<div className='text-disabled'>{t('Inactive')}</div>
						</div>
					</div>
				</DataCard>

				<DataCard title={t('People')} description={t('Number of people in the workspace')}>
					<div className='text-center text-4xl font-semibold'>{data.data.users}</div>
				</DataCard>

				<DataCard title={t('Activation')} description={t('Onboarding funnel: members, invites, forms and first response')}>
					<div className='flex items-center justify-between gap-4'>
						<FunnelStep label={t('Members')} value={data.data.activation.members} />
						<FunnelStep label={t('Pending invites')} value={data.data.activation.pendingInvites} />
						<FunnelStep label={t('Forms')} value={data.data.activation.forms} />
						<FunnelStep label={t('Responses')} value={data.data.activation.responses} />
					</div>
					<p className='mt-3 text-sm font-medium'>{data.data.activation.activated ? t('Activated: first response received') : t('Not activated yet: waiting for the first response')}</p>
				</DataCard>
			</div>
		</div>
	);
}

function FunnelStep(props: { label: string; value: number }) {
	return (
		<div className='flex flex-col items-center'>
			<div className='text-2xl font-semibold'>{props.value}</div>
			<div className='text-xs text-disabled'>{props.label}</div>
		</div>
	);
}
