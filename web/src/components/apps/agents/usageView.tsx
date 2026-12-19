'use client';

import { useGetAgentUsageQuery, useRequestAgentBudgetMutation, useUpdateAgentAllowanceMutation } from '@/api/agents/client';
import { baseUrl } from '@/api/config';
import { AgentAccountUsage, AgentUsageUser } from '@/utils/types';
import { cn } from '@/utils/helpers';
import Link from '@/compat/link';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

function percentOf(account: AgentAccountUsage) {
	if (account.limit <= 0) return 0;
	return Math.min(((account.used + account.reserved) / account.limit) * 100, 100);
}

function AccountCard(props: { title: string; account: AgentAccountUsage }) {
	const { t } = useTranslation();
	const percent = percentOf(props.account);
	return (
		<div className='rounded-lg border border-gray-200 p-4'>
			<p className='text-sm font-medium text-gray-900'>{props.title}</p>
			<div className='mt-3 h-2 w-full overflow-hidden rounded-full bg-gray-200' aria-hidden>
				<div
					className={cn('h-full', percent >= 100 ? 'bg-red-500' : percent >= 80 ? 'bg-amber-500' : 'bg-gray-600')}
					style={{ width: `${percent}%` }}
				/>
			</div>
			<dl className='@vsm:grid-cols-4 mt-3 grid grid-cols-2 gap-2 text-xs'>
				{[
					['Limit', props.account.limit],
					['Reserved', props.account.reserved],
					['Used', props.account.used],
					['Remaining', props.account.remaining],
				].map(([label, value]) => (
					<div key={String(label)}>
						<dt className='text-gray-500'>{t(String(label))}</dt>
						<dd className='font-medium text-gray-900'>{Math.round(Number(value))}</dd>
					</div>
				))}
			</dl>
		</div>
	);
}

function AllowanceEditor(props: { workspaceId: string; user: AgentUsageUser }) {
	const { t } = useTranslation();
	const [limit, setLimit] = useState(String(Math.round(props.user.limit)));
	const update = useUpdateAgentAllowanceMutation(props.workspaceId);
	const userId = props.user.user_id;
	if (!userId) return null;
	return (
		<div className='flex items-center gap-1'>
			<input
				type='number'
				min={0}
				aria-label={t('Allowance')}
				className='w-20 rounded border border-gray-300 px-2 py-1 text-xs'
				value={limit}
				onChange={(event) => setLimit(event.target.value)}
			/>
			<button
				type='button'
				className='rounded bg-gray-900 px-2 py-1 text-xs text-white disabled:opacity-50'
				disabled={update.isPending}
				onClick={() =>
					update.mutate(
						{ userId, limit: Number(limit) },
						{
							onSuccess: () => toast.success(t('Allowance updated')),
							onError: () => toast.error(t('Could not update the allowance')),
						}
					)
				}
			>
				{t('Save')}
			</button>
		</div>
	);
}

export function UsageView(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const { data, isPending } = useGetAgentUsageQuery(props.workspaceId);
	const requestBudget = useRequestAgentBudgetMutation(props.workspaceId);

	if (isPending) return <p className='text-sm text-gray-500'>{t('Loading')}…</p>;
	const usage = data?.data;
	if (!usage) return null;

	const exhausted = usage.my_allowance.limit > 0 && usage.my_allowance.remaining <= 0;

	return (
		<div className='flex flex-col gap-4'>
			<div>
				<h1 className='text-2xl leading-6 font-semibold text-gray-900'>{t('Usage')}</h1>
				<p className='mt-2 text-sm text-gray-700'>{t('The workspace pays for agent runs; each member has an allowance inside the pool.')}</p>
				<p className='mt-1 text-xs text-gray-500'>
					{t('This month')}: {usage.period_start}
					{usage.reset_date ? ` · ${t('Reset date')}: ${usage.reset_date}` : ''} ·{' '}
					<Link href={`/app/${props.workspaceId}/connections`} className='underline'>
						{t('Manage connections')}
					</Link>{' '}
					·{' '}
					<a href={`${baseUrl}/${props.workspaceId}/agents/usage?format=csv`} className='underline'>
						{t('Export CSV')}
					</a>
				</p>
			</div>

			{exhausted ? (
				<div className='flex flex-wrap items-center gap-3 rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-800'>
					<span>
						{t('Your allowance is exhausted')} · {t('Ask your admin for more budget')}
					</span>
					<button
						type='button'
						className='rounded bg-amber-800 px-2 py-1 text-white disabled:opacity-50'
						disabled={requestBudget.isPending}
						onClick={() =>
							requestBudget.mutate(undefined, {
								onSuccess: () => toast.success(t('Request sent to your workspace admin')),
								onError: () => toast.error(t('Could not send the request')),
							})
						}
					>
						{t('Request more')}
					</button>
				</div>
			) : null}

			{usage.pool.limit <= 0 ? (
				<div className='rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-800'>
					{t('No credit pool is set for this workspace yet.')}{' '}
					<Link className='underline' href={`/app/${props.workspaceId}/admin?tab=agents`}>
						{t('Set one in Admin → Agents.')}
					</Link>
				</div>
			) : null}

			<div className='@vmd:grid-cols-2 grid gap-3'>
				<AccountCard title={t('Your allowance')} account={usage.my_allowance} />
				<AccountCard title={t('Workspace pool')} account={usage.pool} />
				<AccountCard title={t('Background runs')} account={usage.background} />
			</div>

			{usage.top_consumers?.length ? (
				<div className='rounded-lg border border-gray-200 p-4'>
					<p className='text-sm font-medium text-gray-900'>{t('Top consumers')}</p>
					<ul className='mt-2 flex flex-col gap-1 text-sm'>
						{usage.top_consumers.map((agent) => (
							<li key={agent.agent_id ?? agent.agent_name} className='flex justify-between'>
								<span>{agent.agent_name || t('Deleted agent')}</span>
								<span className='font-medium'>{Math.round(agent.used)}</span>
							</li>
						))}
					</ul>
				</div>
			) : null}

			{usage.users?.length ? (
				<div className='overflow-x-auto rounded-lg border border-gray-200'>
					<table className='w-full text-start text-sm'>
						<thead className='bg-gray-50 text-xs text-gray-500'>
							<tr>
								<th className='p-2 font-medium'>{t('Member')}</th>
								<th className='p-2 font-medium'>{t('Limit')}</th>
								<th className='p-2 font-medium'>{t('Reserved')}</th>
								<th className='p-2 font-medium'>{t('Used')}</th>
								<th className='p-2 font-medium'>{t('Remaining')}</th>
								<th className='p-2 font-medium'>{t('Allowance')}</th>
							</tr>
						</thead>
						<tbody>
							{[...usage.users]
								.sort((a, b) => b.used - a.used)
								.map((user) => (
									<tr key={user.id} className='border-t border-gray-100'>
										<td className='p-2'>
											{user.user_name}
											<span className='block text-xs text-gray-400'>{user.user_email}</span>
										</td>
										<td className='p-2'>{Math.round(user.limit)}</td>
										<td className='p-2'>{Math.round(user.reserved)}</td>
										<td className='p-2'>{Math.round(user.used)}</td>
										<td className='p-2'>{Math.round(user.limit - user.reserved - user.used)}</td>
										<td className='p-2'>
											<AllowanceEditor workspaceId={props.workspaceId} user={user} />
										</td>
									</tr>
								))}
						</tbody>
					</table>
				</div>
			) : null}

			{usage.agents?.length ? (
				<div className='overflow-x-auto rounded-lg border border-gray-200'>
					<table className='w-full text-start text-sm'>
						<thead className='bg-gray-50 text-xs text-gray-500'>
							<tr>
								<th className='p-2 font-medium'>{t('Agent')}</th>
								<th className='p-2 font-medium'>{t('Credits used')}</th>
							</tr>
						</thead>
						<tbody>
							{usage.agents.map((agent) => (
								<tr key={agent.agent_id ?? agent.agent_name} className='border-t border-gray-100'>
									<td className='p-2'>{agent.agent_name || t('Deleted agent')}</td>
									<td className='p-2'>{Math.round(agent.used)}</td>
								</tr>
							))}
						</tbody>
					</table>
				</div>
			) : null}
		</div>
	);
}
