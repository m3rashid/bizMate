'use client';

import {
	NotificationPreference,
	notificationCategories,
	useGetNotificationPreferencesQuery,
	useGetNotificationsQuery,
	useMarkAllNotificationsReadMutation,
	useMarkNotificationReadMutation,
	useUpdateNotificationPreferenceMutation,
} from '@/api/notifications';
import { Button } from '@/components/lib/button';
import { Card } from '@/components/lib/card';
import { PageLoader } from '@/components/lib/loaders';
import { Pagination } from '@/components/lib/pagination';
import { cn } from '@/utils/helpers';
import { useFormatDateTime } from '@/hooks/dateLocale';
import Link from 'next/link';
import { useState, useEffect } from 'react';
import { useTranslation } from 'react-i18next';

export function NotificationsCenter(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const [page, setPage] = useState(1);
	const [category, setCategory] = useState('');

	const { data, isPending } = useGetNotificationsQuery(props.workspaceId, page, category || undefined);
	const { data: preferences } = useGetNotificationPreferencesQuery(props.workspaceId);
	const markRead = useMarkNotificationReadMutation(props.workspaceId);
	const markAllRead = useMarkAllNotificationsReadMutation(props.workspaceId);
	const updatePreference = useUpdateNotificationPreferenceMutation(props.workspaceId);

	// edits apply to a local copy first: two quick toggles must not each send
	// the other switch's stale value from the last fetched row
	const [localPreferences, setLocalPreferences] = useState<NotificationPreference[]>([]);
	useEffect(() => {
		if (preferences?.data) setLocalPreferences(preferences.data);
	}, [preferences?.data]);

	function savePreference(next: NotificationPreference) {
		setLocalPreferences((current) => current.map((item) => (item.category === next.category ? next : item)));
		updatePreference.mutate(next);
	}

	const docs = data?.data.docs ?? [];

	return (
		<div className='mx-auto flex max-w-3xl flex-col gap-6 p-2 sm:p-4'>
			<div className='flex flex-wrap items-center justify-between gap-2'>
				<div>
					<h1 className='text-2xl font-bold'>{t('Notifications')}</h1>
					<p className='text-sm text-disabled'>{t('Everything that happened while you were away')}</p>
				</div>
				<Button size='small' variant='simple' onClick={() => markAllRead.mutate()}>
					{t('Mark all read')}
				</Button>
			</div>

			<div className='flex items-center gap-2'>
				{[{ value: '', label: 'All' }, ...notificationCategories].map((option) => (
					<button
						key={option.value}
						type='button'
						aria-pressed={category === option.value}
						onClick={() => {
							setCategory(option.value);
							setPage(1);
						}}
						className={cn(
							'rounded-full px-3 py-1 text-sm font-medium',
							category === option.value ? 'bg-primary text-white' : 'hover:bg-primaryLight'
						)}
					>
						{t(option.label)}
					</button>
				))}
			</div>

			{isPending ? (
				<PageLoader />
			) : docs.length === 0 ? (
				<div className='flex h-40 items-center justify-center rounded-md border-2 border-gray-200 text-sm text-disabled'>{t('No notifications yet')}</div>
			) : (
				<ul className='flex flex-col divide-y divide-borderColor rounded-md border border-borderColor'>
					{docs.map((notification) => (
						<li key={notification.id} className={cn('flex items-start gap-3 p-3', !notification.read_at && 'bg-primaryLight/10')}>
							<span className={cn('mt-1.5 h-2 w-2 flex-shrink-0 rounded-full', notification.read_at ? 'bg-transparent' : 'bg-primary')} aria-hidden='true' />
							<div className='min-w-0 flex-grow'>
								<Link
									href={notification.link}
									onClick={() => {
										if (!notification.read_at) markRead.mutate(notification.id);
									}}
									className='font-medium hover:underline'
								>
									{notification.title}
								</Link>
								<p className='text-sm text-disabled'>{notification.body}</p>
								<p className='text-xs text-disabled'>{formatDateTime(notification.created_at)}</p>
							</div>
							{notification.read_at ? null : (
								<Button size='small' variant='simple' onClick={() => markRead.mutate(notification.id)}>
									{t('Mark read')}
								</Button>
							)}
						</li>
					))}
				</ul>
			)}

			{data?.data ? (
				<Pagination
					{...data.data}
					onNextClick={() => setPage((current) => current + 1)}
					onPreviousClick={() => setPage((current) => Math.max(1, current - 1))}
				/>
			) : null}

			<Card title={t('Notification settings')} description={t('Choose what reaches you and how')}>
				<div className='flex flex-col divide-y divide-borderColor'>
					{localPreferences.map((preference) => (
						<div key={preference.category} className='flex flex-wrap items-center justify-between gap-3 py-3'>
							<span className='text-sm font-medium'>
								{t(notificationCategories.find((option) => option.value === preference.category)?.label ?? preference.category)}
							</span>
							<div className='flex items-center gap-4'>
								<label className='flex items-center gap-2 text-sm'>
									<input
										type='checkbox'
										checked={preference.in_app}
										onChange={(e) => savePreference({ ...preference, in_app: e.target.checked })}
										className='h-4 w-4 rounded border-gray-300 text-primary focus:ring-primary'
									/>
									{t('In-app')}
								</label>
								<label className='flex items-center gap-2 text-sm'>
									<input
										type='checkbox'
										checked={preference.email}
										onChange={(e) => savePreference({ ...preference, email: e.target.checked })}
										className='h-4 w-4 rounded border-gray-300 text-primary focus:ring-primary'
									/>
									{t('Email')}
								</label>
							</div>
						</div>
					))}
				</div>
			</Card>
		</div>
	);
}
