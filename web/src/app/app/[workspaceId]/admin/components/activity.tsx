'use client';

import { ActivityFilters, activityQueryString, useGetWorkspaceActivityQuery } from '@/api/activity';
import { baseUrl } from '@/api/config';
import { buttonSizes, buttonVariants } from '@/components/lib/button';
import { Chip } from '@/components/lib/chip';
import { EmptyState } from '@/components/lib/emptyState';
import { Input } from '@/components/lib/input';
import { PingLoader } from '@/components/lib/loaders';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { Pagination } from '@/components/lib/pagination';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { useSearchParamsState } from '@/hooks/helpers';
import { usePermission } from '@/hooks/permission';
import { activityDetail, activityTarget, humanizeActivityCode, knownActivityCodes } from '@/utils/activity';
import { cn } from '@/utils/helpers';
import { PERMISSION_READ, permissionObjectTypes } from '@/utils/constants';
import { Activity } from '@/utils/types';
import { useFormatDateTime } from '@/hooks/dateLocale';
import FunnelIcon from '@heroicons/react/24/outline/FunnelIcon';
import TableCellsIcon from '@heroicons/react/24/outline/TableCellsIcon';
import { Link } from 'next-view-transitions';
import { Fragment, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

const levelStyles = ['bg-cyan-500', 'bg-orange-500', 'bg-red-500'];
const levelNames = ['Info', 'Warning', 'Error'];

// activity data is a flat-ish JSON object: show it as readable key/value rows
function detailValue(value: unknown) {
	if (value === null || value === undefined || value === '') return '-';
	if (typeof value === 'object') return JSON.stringify(value);
	return String(value);
}

export function ActivityTab(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const { hasPermission } = usePermission();
	const [filters, setFilters] = useState<ActivityFilters>({});
	const [filtersOpen, setFiltersOpen] = useState(false);
	const [userEmail, setUserEmail] = useState('');
	const [expandedActivity, setExpandedActivity] = useState<string | null>(null);
	const [pageParam, setPageParam] = useSearchParamsState('page', '1');
	const page = Math.max(parseInt(pageParam) || 1, 1);
	const setPage = (next: number) => setPageParam(String(Math.max(next, 1)));
	const { data, isPending, isFetching } = useGetWorkspaceActivityQuery(props.workspaceId, page, 15, filters);

	// typing must not fire a request per keystroke
	const lastUserEmail = useRef(userEmail);
	useEffect(() => {
		// the mount run must not reset the page: it fires 300ms later and would
		// undo a click on Next made in the meantime
		if (lastUserEmail.current === userEmail) return;
		lastUserEmail.current = userEmail;
		const timer = setTimeout(() => {
			setFilters((prev) => ({ ...prev, userEmail: userEmail || undefined }));
			setPage(1);
		}, 300);
		return () => clearTimeout(timer);
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [userEmail]);

	if (!hasPermission('activity', PERMISSION_READ)) return <UnAuthorizedPage />;

	function updateFilters(next: ActivityFilters) {
		setFilters((prev) => ({ ...prev, ...next }));
		setPage(1);
	}

	const pagination = data?.data;

	return (
		<div className='flex flex-col gap-4'>
			<div className='flex flex-wrap items-center justify-between gap-2'>
				<div>
					<h1 className='text-2xl leading-6 font-semibold text-gray-900'>{t('Workspace Activity')}</h1>
					<p className='mt-2 text-sm text-gray-700'>{t('Who changed what and when, across the workspace')}</p>
				</div>
				<div className='flex flex-wrap items-center gap-2'>
					<button
						type='button'
						aria-expanded={filtersOpen}
						onClick={() => setFiltersOpen((open) => !open)}
						className={cn(
							buttonVariants.simple,
							buttonSizes.small,
							'inline-flex items-center justify-center gap-x-2 rounded-md font-semibold shadow-xs focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-gray-200'
						)}
					>
						<FunnelIcon className='h-4 w-4' />
						{t('Filters')}
					</button>
					<a
						href={`${baseUrl}/${props.workspaceId}/activity/export?${activityQueryString(filters)}`}
						className={cn(
							buttonVariants.sucess,
							buttonSizes.small,
							'inline-flex items-center justify-center gap-x-2 rounded-md font-semibold text-white shadow-xs focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-success'
						)}
					>
						<TableCellsIcon className='h-5 w-5' />
						{t('Export')}
					</a>
				</div>
			</div>

			<div
				className={cn('grid grid-cols-1 items-end gap-3 rounded-lg p-3 ring-1 ring-gray-100 sm:grid-cols-2 lg:grid-cols-6', !filtersOpen && 'hidden')}
			>
				<Input
					name='userEmail'
					label={t('User email')}
					placeholder='user@example.com'
					value={userEmail}
					onChange={(e) => setUserEmail(e.target.value)}
				/>
				<SingleSelectInput
					name='objectType'
					label={t('Object type')}
					value={filters.objectType || ''}
					onChange={(value) => updateFilters({ objectType: value || undefined })}
					options={[{ label: t('All'), value: '' }, ...permissionObjectTypes.map((value) => ({ label: t(value), value }))]}
				/>
				<SingleSelectInput
					name='logLevel'
					label={t('Level')}
					value={filters.logLevel || ''}
					onChange={(value) => updateFilters({ logLevel: value || undefined })}
					options={[
						{ label: t('All'), value: '' },
						{ label: t('Info'), value: '0' },
						{ label: t('Warning'), value: '1' },
						{ label: t('Error'), value: '2' },
					]}
				/>
				<SingleSelectInput
					name='code'
					label={t('Event')}
					value={filters.code || ''}
					onChange={(value) => updateFilters({ code: value || undefined })}
					options={[{ label: t('All'), value: '' }, ...knownActivityCodes.map((code) => ({ label: t(humanizeActivityCode(code)), value: code }))]}
				/>
				<Input
					name='from'
					type='date'
					label={t('From')}
					value={filters.from || ''}
					onChange={(e) => updateFilters({ from: e.target.value || undefined })}
				/>
				<Input name='to' type='date' label={t('To')} value={filters.to || ''} onChange={(e) => updateFilters({ to: e.target.value || undefined })} />
			</div>

			{isPending || isFetching ? (
				<div className='flex h-72 items-center justify-center'>
					<PingLoader className='h-12 w-12 border-8' />
				</div>
			) : !pagination || pagination.docs.length === 0 ? (
				<EmptyState title={t('No activity found')} description={t('Try clearing the filters')} />
			) : (
				<div className='overflow-x-auto'>
					<table className='w-full'>
						<thead>
							<tr className='bg-pageBg'>
								{['Level', 'Time', 'User', 'Action', 'Target'].map((column) => (
									<th key={column} scope='col' className='p-3 text-left text-sm font-semibold'>
										{t(column)}
									</th>
								))}
							</tr>
						</thead>
						<tbody>
							{pagination.docs.map((activity: Activity) => {
								const target = activityTarget(activity, props.workspaceId);
								const detail = activityDetail(activity);
								const expanded = expandedActivity === activity.id;
								return (
									<Fragment key={activity.id}>
										<tr className='border-borderColor border-t align-top'>
											<td className='px-3 py-2 text-sm whitespace-nowrap'>
												<Chip size='small' className='inline-flex items-center gap-1'>
													<span className={`h-2 w-2 rounded-full ${levelStyles[activity.logLevel] ?? 'bg-gray-400'}`} />
													{t(levelNames[activity.logLevel] ?? 'Info')}
												</Chip>
											</td>
											<td className='px-3 py-2 text-sm whitespace-nowrap'>{formatDateTime(activity.time)}</td>
											<td className='px-3 py-2 text-sm whitespace-nowrap'>{activity.userEmail || '-'}</td>
											<td className='px-3 py-2 text-sm'>
												<div className='font-medium'>{t(humanizeActivityCode(activity.code))}</div>
												{detail ? <div className='text-disabled text-xs'>{detail}</div> : null}
												{activity.data ? (
													<button
														type='button'
														aria-expanded={expanded}
														className='text-disabled mt-1 cursor-pointer text-xs hover:text-gray-700'
														onClick={() => setExpandedActivity(expanded ? null : activity.id)}
													>
														{t(expanded ? 'Close' : 'Details')}
													</button>
												) : null}
											</td>
											<td className='px-3 py-2 text-sm whitespace-nowrap'>
												{target ? (
													<Link href={target.href} className='text-primary hover:text-danger'>
														{t(target.label)}
													</Link>
												) : (
													'-'
												)}
											</td>
										</tr>
										{expanded && activity.data ? (
											<tr className='border-borderColor border-t bg-gray-50'>
												<td colSpan={5} className='px-3 py-2'>
													<dl className='grid max-h-64 grid-cols-[minmax(0,auto)_minmax(0,1fr)] gap-x-6 gap-y-1 overflow-auto text-xs'>
														{Object.entries(activity.data).map(([key, value]) => (
															<Fragment key={key}>
																<dt className='font-medium text-gray-500'>{key}</dt>
																<dd className='break-all text-gray-700'>{detailValue(value)}</dd>
															</Fragment>
														))}
													</dl>
												</td>
											</tr>
										) : null}
									</Fragment>
								);
							})}
						</tbody>
					</table>

					<Pagination
						{...{
							count: pagination.count,
							hasNextPage: pagination.hasNextPage,
							hasPreviousPage: pagination.hasPreviousPage,
							limit: pagination.limit,
							page: pagination.page,
							totalDocs: pagination.totalDocs,
							onNextClick: () => setPage(page + 1),
							onPreviousClick: () => setPage(page - 1),
						}}
					/>
				</div>
			)}
		</div>
	);
}
