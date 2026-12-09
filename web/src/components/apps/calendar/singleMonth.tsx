'use client';

import { useGetCalendarEventsQuery } from '@/api/calendar/clients';
import { useCalendar } from '@/hooks/calendar';
import { activateOnKey, cn } from '@/utils/helpers';
import { addWeeks, eachDayOfInterval, endOfMonth, endOfWeek, format, isSameDay, isSameMonth, startOfMonth, startOfWeek } from 'date-fns';
import { MouseEvent } from 'react';
import { useParams } from 'next/navigation';

export type SingleMonthCalendarProps = {};

export function SingleMonthCalendar(props: SingleMonthCalendarProps) {
	const { getActiveDate, setCalendar, setEditEvent } = useCalendar();
	const params = useParams();
	const { data: eventsRes } = useGetCalendarEventsQuery(params.workspaceId as string);
	const rawEvents = eventsRes?.data || [];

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
						<h3 className='font-semibold'>{format(day, 'EEE')}</h3>
					</div>
				);
			})}

			{days.map((day) => {
				const dayEvents = rawEvents.filter((event) => isSameDay(new Date(event.start_time), day));
				return (
					<div
						key={day.toString()}
						role='button'
						tabIndex={0}
						aria-label={format(day, 'PPP')}
						onKeyDown={activateOnKey(() => handleClick({ stopPropagation: () => {} } as MouseEvent<HTMLDivElement>, day))}
						onClick={(e) => handleClick(e, day)}
						className={cn(
							'h-48 cursor-pointer select-none overflow-hidden rounded-md border-b border-r border-disabledLight',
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
									title={event.name}
								>
									{event.name}
								</div>
							))}
						</div>
					</div>
				);
			})}
		</div>
	);
}
