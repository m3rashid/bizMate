'use client';

import { useGetCalendarEventsQuery } from '@/api/calendar/clients';
import { useGetTasks } from '@/api/tasks/client';
import { CalendarEmptyState } from './calendarEmptyState';
import { useCalendar } from '@/hooks/calendar';
import { useDateLocale } from '@/hooks/dateLocale';
import { activateOnKey, cn } from '@/utils/helpers';
import { addWeeks, eachDayOfInterval, endOfMonth, endOfWeek, format, isSameDay, isSameMonth, startOfMonth, startOfWeek } from 'date-fns';
import { MouseEvent } from 'react';
import Link from 'next/link';
import { useParams } from 'next/navigation';

export type SingleMonthCalendarProps = {};

export function SingleMonthCalendar(props: SingleMonthCalendarProps) {
	const { getActiveDate, setCalendar, setEditEvent } = useCalendar();
	const locale = useDateLocale();
	const params = useParams();
	const { data: eventsRes } = useGetCalendarEventsQuery(params.workspaceId as string);
	const rawEvents = eventsRes?.data || [];

	const calendarStart = startOfWeek(startOfMonth(getActiveDate()));
	const calendarEnd = endOfWeek(endOfMonth(getActiveDate()));
	const { data: tasksRes } = useGetTasks(params.workspaceId as string, {
		dueFrom: calendarStart.toISOString(),
		dueTo: calendarEnd.toISOString(),
		limit: 100,
	});
	const dueTasks = (tasksRes?.data.docs || []).filter((task) => task.due_date);

	if (rawEvents.length === 0 && dueTasks.length === 0) return <CalendarEmptyState />;

	const days = eachDayOfInterval({
		start: startOfWeek(startOfMonth(getActiveDate())),
		end: endOfWeek(endOfMonth(getActiveDate())),
	});

	const daysInWeek = eachDayOfInterval({
		start: startOfWeek(getActiveDate()),
		end: addWeeks(getActiveDate(), 1),
	}).slice(0, 7);

	function handleClick(e: MouseEvent<HTMLDivElement>, date: Date) {
		e.stopPropagation();
		setCalendar((prev) => ({
			...prev,
			addEditModalOpen: true,
			day: date.getDate(),
			month: date.getMonth(),
			year: date.getFullYear(),
		}));
	}

	return (
		<div className='grid-rows-24 relative grid grid-cols-7 pb-12'>
			{daysInWeek.map((day) => {
				return (
					<div key={day.toString()} className='col-span-1 flex flex-col items-center justify-center gap-1 pb-2 text-center'>
						<h3 className='font-semibold'>{format(day, 'EEE', { locale })}</h3>
					</div>
				);
			})}

			{days.map((day) => {
				const dayEvents = rawEvents.filter((event) => isSameDay(new Date(event.start_time), day));
				const dayTasks = dueTasks.filter((task) => isSameDay(new Date(task.due_date as string), day));
				return (
					<div
						key={day.toString()}
						role='button'
						tabIndex={0}
						aria-label={format(day, 'd MMMM yyyy', { locale })}
						onKeyDown={activateOnKey(() => handleClick({ stopPropagation: () => {} } as MouseEvent<HTMLDivElement>, day))}
						onClick={(e) => handleClick(e, day)}
						className={cn(
							'aspect-square cursor-pointer select-none overflow-hidden rounded-md border-b border-r border-disabledLight',
							isSameDay(day, new Date()) ? 'border-2 border-primary' : '',
							isSameMonth(day, getActiveDate()) ? 'hover:bg-primaryLight' : 'pointer-events-none cursor-default rounded-none bg-gray-100'
						)}
					>
						<div className='p-2'>{isSameMonth(day, getActiveDate()) ? format(day, 'd') : ''}</div>
						<div className='flex flex-col gap-1 px-1'>
							{dayEvents.map((event) => (
								<div
									key={`${event.id}-${event.start_time}`}
									role='button'
									tabIndex={0}
									onKeyDown={activateOnKey(() => setEditEvent(event))}
									onClick={(e) => {
										e.stopPropagation();
										setEditEvent(event);
									}}
									className='cursor-pointer truncate rounded bg-blue-600 px-2 py-1 text-xs text-white focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'
									style={{ backgroundColor: event.color || undefined }}
									title={event.name}
								>
									{event.name}
								</div>
							))}
							{dayTasks.map((task) => (
								<Link
									key={task.id}
									href={`/app/${params.workspaceId}/tasks?task=${task.id}`}
									onClick={(e) => e.stopPropagation()}
									className='truncate rounded bg-green-600 px-2 py-1 text-xs text-white'
									title={task.title}
								>
									{task.title}
								</Link>
							))}
						</div>
					</div>
				);
			})}
		</div>
	);
}
