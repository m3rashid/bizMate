'use client';

import { useGetCalendarEventsQuery } from '@/api/calendar/clients';
import { useGetTasks } from '@/api/tasks/client';
import { CalendarEmptyState } from './calendarEmptyState';
import { useCalendar } from '@/hooks/calendar';
import { useDateLocale } from '@/hooks/dateLocale';
import { useTranslation } from 'react-i18next';
import { activateOnKey } from '@/utils/helpers';
import { endOfDay, format, isSameDay, startOfDay } from 'date-fns';
import { MouseEvent } from 'react';
import Link from 'next/link';
import { useParams } from 'next/navigation';

export type SingleDayCalendarProps = {};

const hourHeight = 36.9;
const maxBoxHeight = 24 * hourHeight;

export function SingleDayCalendar(props: SingleDayCalendarProps) {
	const { getActiveDate, setCalendar, setEditEvent } = useCalendar();
	const locale = useDateLocale();
	const { t } = useTranslation();
	const params = useParams();
	const { data: eventsRes } = useGetCalendarEventsQuery(params.workspaceId as string);
	const rawEvents = eventsRes?.data || [];

	const activeDate = getActiveDate();
	const dayEvents = rawEvents.filter((event) => isSameDay(new Date(event.start_time), activeDate));
	const { data: tasksRes } = useGetTasks(params.workspaceId as string, {
		dueFrom: startOfDay(activeDate).toISOString(),
		dueTo: endOfDay(activeDate).toISOString(),
		limit: 100,
	});
	const dayTasks = tasksRes?.data.docs || [];

	if (dayEvents.length === 0 && dayTasks.length === 0) return <CalendarEmptyState />;

	function openAddEvent(hour: number) {
		setCalendar((prev) => ({ ...prev, hour, minute: 0, addEditModalOpen: true }));
	}

	function handleClick(e: MouseEvent<HTMLDivElement>, hour: number) {
		e.stopPropagation();
		openAddEvent(hour);
	}

	return (
		<div className='ml-14 pb-12'>
			<div className='flex items-center gap-2 pb-2'>
				<div className='flex h-7 w-7 items-center justify-center rounded-full bg-primary text-white'>{format(activeDate, 'd')}</div>
				<h3 className='font-semibold'>{format(activeDate, 'EEEE, dd MMMM yyyy', { locale })}</h3>
			</div>

			{dayTasks.length > 0 ? (
				<div className='mb-2 flex flex-col gap-1'>
					{dayTasks.map((task) => (
						<Link
							key={task.id}
							href={`/app/${params.workspaceId}/tasks?task=${task.id}`}
							className='truncate rounded bg-green-600 px-2 py-1 text-xs text-white'
						>
							{task.title}
						</Link>
					))}
				</div>
			) : null}

			<div className='relative'>
				{/* hour labels live in the left gutter, outside the event layer */}
				<div className='pointer-events-none absolute -left-14 top-0 w-14'>
					{[...Array(24)].map((_, hour) => (
						<div key={hour} style={{ height: hourHeight }} className='pr-1 text-right text-xs text-disabled'>
							{`${hour}:00`}
						</div>
					))}
				</div>

				{[...Array(24)].map((_, hour) => (
					<div
						key={hour}
						role='button'
						tabIndex={0}
						aria-label={t('Add event at {{time}}', { time: `${hour}:00` })}
						onKeyDown={activateOnKey(() => openAddEvent(hour))}
						onClick={(e) => handleClick(e, hour)}
						style={{ height: hourHeight }}
						className='box-border border-t'
					/>
				))}

				{dayEvents.map((event) => {
				const start = new Date(event.start_time);
				const end = new Date(event.end_time);
				const startHour = start.getHours() + start.getMinutes() / 60;
				const durationHours = (end.getTime() - start.getTime()) / (1000 * 60 * 60);
				const top = Math.min(startHour * hourHeight, maxBoxHeight);
				return (
					<div
						key={`${event.id}-${event.start_time}`}
						role='button'
						tabIndex={0}
						onKeyDown={activateOnKey(() => setEditEvent(event))}
						onClick={(e) => {
							e.stopPropagation();
							setEditEvent(event);
						}}
						className='absolute cursor-pointer overflow-hidden rounded bg-blue-600 p-2 text-white'
						style={{
							top: `${top}px`,
							height: `${Math.max(hourHeight * durationHours, 18)}px`,
							left: '0px',
							width: '95%',
							backgroundColor: event.color || undefined,
						}}
					>
						{event.name}
					</div>
				);
				})}
			</div>
		</div>
	);
}
