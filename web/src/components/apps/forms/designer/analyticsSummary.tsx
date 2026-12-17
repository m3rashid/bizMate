'use client';

import type { FormAnalyticsSummary } from '@/api/forms/client';
import { useTranslation } from 'react-i18next';

function StatCard({ label, value }: { label: string; value: string | number }) {
	return (
		<div className='rounded-md border-2 border-white bg-white p-4 shadow-xs'>
			<p className='text-disabled text-xs font-semibold uppercase'>{label}</p>
			<p className='text-2xl font-bold text-gray-900'>{value}</p>
		</div>
	);
}

function CountList({ title, counts, emptyLabel }: { title: string; counts: Record<string, number>; emptyLabel: string }) {
	const entries = Object.entries(counts).sort((a, b) => b[1] - a[1]);
	return (
		<div className='rounded-md border-2 border-white bg-white p-4 shadow-xs'>
			<h3 className='text-disabled mb-2 font-semibold'>{title}</h3>
			{entries.length === 0 ? (
				<p className='text-disabled text-sm'>{emptyLabel}</p>
			) : (
				<ul className='flex flex-col gap-1 text-sm'>
					{entries.map(([key, count]) => (
						<li key={key} className='flex justify-between gap-2'>
							<span className='truncate'>{key}</span>
							<span className='font-medium'>{count}</span>
						</li>
					))}
				</ul>
			)}
		</div>
	);
}

export function FormAnalyticsSummaryCards({ summary }: { summary: FormAnalyticsSummary }) {
	const { t } = useTranslation();
	const maxBucket = Math.max(1, ...summary.responses_over_time.map((bucket) => bucket.count));

	return (
		<div className='mb-4 flex flex-col gap-4'>
			<div className='@vsm:grid-cols-3 grid grid-cols-1 gap-4'>
				<StatCard label={t('Views')} value={summary.views} />
				<StatCard label={t('Responses')} value={summary.responses} />
				<StatCard label={t('Completion rate')} value={summary.completion_rate === null ? '-' : `${summary.completion_rate}%`} />
			</div>

			{summary.responses_over_time.length ? (
				<div className='rounded-md border-2 border-white bg-white p-4 shadow-xs'>
					<h3 className='text-disabled mb-2 font-semibold'>{t('Responses over time')}</h3>
					<div className='flex h-40 items-end gap-1 overflow-x-auto'>
						{summary.responses_over_time.map((bucket) => (
							<div
								key={bucket.date}
								className='flex min-w-6 flex-1 flex-col items-center justify-end gap-1'
								title={`${bucket.date}: ${bucket.count}`}
							>
								<span className='text-xs text-gray-600'>{bucket.count}</span>
								<div className='bg-primary w-full rounded-t' style={{ height: `${(bucket.count / maxBucket) * 100}%` }} />
								<span className='text-disabled text-[10px]'>{bucket.date.slice(5)}</span>
							</div>
						))}
					</div>
				</div>
			) : null}

			<div className='@vsm:grid-cols-2 grid grid-cols-1 gap-4'>
				<CountList title={t('Sources')} counts={summary.sources} emptyLabel={t('No views yet')} />
				<CountList title={t('Devices')} counts={summary.devices} emptyLabel={t('No views yet')} />
			</div>

			{summary.drop_off.length ? (
				<div className='rounded-md border-2 border-white bg-white p-4 shadow-xs'>
					<h3 className='text-disabled mb-2 font-semibold'>{t('Drop-off per question')}</h3>
					<div className='overflow-x-auto'>
						<table className='w-full text-sm'>
							<thead>
								<tr className='text-disabled text-start text-xs uppercase'>
									<th className='py-1'>{t('Question')}</th>
									<th className='py-1'>{t('Answered')}</th>
									<th className='py-1'>{t('Dropped')}</th>
								</tr>
							</thead>
							<tbody>
								{summary.drop_off.map((field) => (
									<tr key={field.name} className='border-borderColor border-t'>
										<td className='py-1'>{field.label}</td>
										<td className='py-1'>{field.answered}</td>
										<td className='py-1'>{field.dropped}</td>
									</tr>
								))}
							</tbody>
						</table>
					</div>
				</div>
			) : null}
		</div>
	);
}
