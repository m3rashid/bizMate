'use client';

import {
	useGetNotificationsQuery,
	useGetUnreadNotificationsCountQuery,
	useMarkAllNotificationsReadMutation,
	useMarkNotificationReadMutation,
} from '@/api/notifications';
import { Popover, PopoverButton, PopoverPanel } from '@headlessui/react';
import BellIcon from '@heroicons/react/24/outline/BellIcon';
import { useFormatDateTime } from '@/hooks/dateLocale';
import Link from 'next/link';
import { useTranslation } from 'react-i18next';

export function NotificationBell(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const { data: unread } = useGetUnreadNotificationsCountQuery(props.workspaceId);
	const { data: notifications } = useGetNotificationsQuery(props.workspaceId);
	const markRead = useMarkNotificationReadMutation(props.workspaceId);
	const markAllRead = useMarkAllNotificationsReadMutation(props.workspaceId);

	const unreadCount = unread?.data ?? 0;
	const docs = notifications?.data.docs ?? [];

	return (
		<Popover className='relative'>
			<div className='relative'>
				<PopoverButton className='relative flex h-8 w-8 items-center justify-center rounded-full text-gray-700 hover:bg-gray-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'>
					<BellIcon className='h-5 w-5' aria-hidden='true' />
					<span className='sr-only'>{unreadCount > 0 ? `${t('Notifications')} (${unreadCount})` : t('Notifications')}</span>
				</PopoverButton>
				{unreadCount > 0 ? (
					<span
						aria-hidden='true'
						className='pointer-events-none absolute -right-0.5 -top-0.5 flex h-4 min-w-4 items-center justify-center rounded-full bg-danger px-1 text-[10px] font-semibold text-white'
					>
						{unreadCount}
					</span>
				) : null}
			</div>

			<PopoverPanel
				transition
				className='absolute right-0 z-10 mt-1.5 w-80 origin-top-right overflow-hidden rounded-lg bg-white text-sm shadow-lg ring-1 ring-primary ring-opacity-25 transition data-[closed]:-translate-y-2 data-[closed]:opacity-0 data-[enter]:duration-200 data-[leave]:duration-150'
			>
				<div className='flex items-center justify-between border-b border-borderColor px-3 py-2'>
					<span className='font-semibold'>{t('Notifications')}</span>
					<button type='button' className='text-xs text-primary hover:underline' onClick={() => markAllRead.mutate()}>
						{t('Mark all read')}
					</button>
				</div>

				{docs.length === 0 ? (
					<p className='px-3 py-6 text-center text-disabled'>{t('No notifications yet')}</p>
				) : (
					<ul className='max-h-80 overflow-y-auto'>
						{docs.map((notification) => (
							<li key={notification.id} className={notification.read_at ? '' : 'bg-primaryLight/20'}>
								<Link
									href={notification.link}
									onClick={() => {
										if (!notification.read_at) markRead.mutate(notification.id);
									}}
									className='block px-3 py-2 hover:bg-gray-50'
								>
									<span className='flex items-start gap-2'>
										{notification.read_at ? null : <span className='mt-1.5 h-2 w-2 flex-shrink-0 rounded-full bg-primary' aria-hidden='true' />}
										<span className='min-w-0'>
											<span className='block truncate font-medium'>{notification.title}</span>
											<span className='block truncate text-xs text-disabled'>{notification.body}</span>
											<span className='block text-xs text-disabled'>{formatDateTime(notification.created_at, { year: false })}</span>
										</span>
									</span>
								</Link>
							</li>
						))}
					</ul>
				)}

				<Link
					href={`/app/${props.workspaceId}/notifications`}
					className='block border-t border-borderColor p-2 text-center text-primary hover:bg-gray-50'
				>
					{t('View all notifications')}
				</Link>
			</PopoverPanel>
		</Popover>
	);
}
