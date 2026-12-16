'use client';

import {
	useGetNotificationsQuery,
	useGetUnreadNotificationsCountQuery,
	useMarkAllNotificationsReadMutation,
	useMarkNotificationReadMutation,
} from '@/api/notifications';
import { cn, safeHref } from '@/utils/helpers';
import { Popover, PopoverButton, PopoverPanel } from '@headlessui/react';
import BellIcon from '@heroicons/react/24/outline/BellIcon';
import { useFormatDateTime } from '@/hooks/dateLocale';
import Link from 'next/link';
import { RefObject, useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';

// closes the popover on any press outside it, including presses on elements
// that swallow the event before Headless UI sees them
function CloseOnOutsidePress(props: { open: boolean; close: () => void; containers: Array<RefObject<HTMLElement>> }) {
	const { open, close, containers } = props;
	useEffect(() => {
		if (!open) return;
		function handlePress(event: PointerEvent) {
			const target = event.target as Node;
			if (containers.some((container) => container.current?.contains(target))) return;
			close();
		}
		document.addEventListener('pointerdown', handlePress, true);
		return () => document.removeEventListener('pointerdown', handlePress, true);
	}, [open, close, containers]);
	return null;
}

export function NotificationBell(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const buttonRef = useRef<HTMLDivElement>(null);
	const panelRef = useRef<HTMLDivElement>(null);
	const { data: unread } = useGetUnreadNotificationsCountQuery(props.workspaceId);
	const { data: notifications } = useGetNotificationsQuery(props.workspaceId);
	const markRead = useMarkNotificationReadMutation(props.workspaceId);
	const markAllRead = useMarkAllNotificationsReadMutation(props.workspaceId);

	const unreadCount = unread?.data ?? 0;
	const docs = notifications?.data.docs ?? [];

	return (
		<Popover className='relative'>
			{({ open, close }) => (
				<>
					<CloseOnOutsidePress open={open} close={close} containers={[buttonRef, panelRef]} />

					<div ref={buttonRef} className='relative'>
						<PopoverButton className='focus-visible:outline-primary relative flex h-8 w-8 items-center justify-center rounded-full text-gray-700 hover:bg-gray-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2'>
							<BellIcon className='h-5 w-5' aria-hidden='true' />
							<span className='sr-only'>{unreadCount > 0 ? `${t('Notifications')} (${unreadCount})` : t('Notifications')}</span>
						</PopoverButton>
						{unreadCount > 0 ? (
							<span
								aria-hidden='true'
								className='bg-danger pointer-events-none absolute -top-0.5 -right-0.5 flex h-4 min-w-4 items-center justify-center rounded-full px-1 text-[10px] font-semibold text-white'
							>
								{unreadCount}
							</span>
						) : null}
					</div>

					<PopoverPanel
						ref={panelRef}
						transition
						anchor='bottom end'
						className='ring-primary/25 z-10 w-80 overflow-hidden rounded-lg bg-white text-sm shadow-lg ring-1 transition [--anchor-gap:6px] data-[closed]:-translate-y-2 data-[closed]:opacity-0 data-[enter]:duration-200 data-[leave]:duration-150'
					>
						<div className='border-borderColor flex items-center justify-between border-b px-3 py-2.5'>
							<span className='font-semibold'>{t('Notifications')}</span>
							<button type='button' className='text-primary text-xs font-medium hover:underline' onClick={() => markAllRead.mutate()}>
								{t('Mark all read')}
							</button>
						</div>

						{docs.length === 0 ? (
							<p className='text-disabled px-3 py-6 text-center'>{t('No notifications yet')}</p>
						) : (
							<ul className='divide-borderColor max-h-80 divide-y overflow-y-auto'>
								{docs.map((notification) => (
									<li key={notification.id} className={notification.read_at ? '' : 'bg-primaryLight/10'}>
										<Link
											href={safeHref(notification.link) ?? '#'}
											onClick={() => {
												if (!notification.read_at) markRead.mutate(notification.id);
											}}
											className='flex items-start gap-2 px-3 py-2.5 hover:bg-gray-50'
										>
											<span
												className={cn('mt-1.5 h-2 w-2 shrink-0 rounded-full', notification.read_at ? 'bg-transparent' : 'bg-primary')}
												aria-hidden='true'
											/>
											<span className='min-w-0 flex-1'>
												<span className='block truncate font-medium'>{notification.title}</span>
												<span className='text-disabled block truncate text-xs'>{notification.body}</span>
												<span className='text-disabled block text-xs'>{formatDateTime(notification.created_at, { year: false })}</span>
											</span>
										</Link>
									</li>
								))}
							</ul>
						)}

						<Link
							href={`/app/${props.workspaceId}/notifications`}
							className='border-borderColor text-primary block border-t p-2 text-center text-sm font-medium hover:bg-gray-50'
						>
							{t('View all notifications')}
						</Link>
					</PopoverPanel>
				</>
			)}
		</Popover>
	);
}
