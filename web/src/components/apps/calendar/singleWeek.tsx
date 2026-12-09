'use client';

import { useGetCalendarEventsQuery } from '@/api/calendar/clients';
import { useCalendar } from '@/hooks/calendar';
import { activateOnKey, cn } from '@/utils/helpers';
import { addDays, eachDayOfInterval, format, isSameDay, startOfWeek } from 'date-fns';
import { useParams } from 'next/navigation';
import { MouseEvent } from 'react';

export type SingleWeekCalendarProps = {};

type CalendarEventBox = {
	id: string;
	title: string;
	start: Date;
	end: Date;
};

const getTimeDiffInHours = (start: Date, end: Date) => {
	return (end.getTime() - start.getTime()) / (1000 * 60 * 60);
};

const hourHeight = 36.9;
const maxBoxHeight = 24 * hourHeight;
const dayWidth = 100 / 7;

const getEventStyles = (event: CalendarEventBox) => {
	const startHour = event.start.getHours() + event.start.getMinutes() / 60;
	const durationHours = getTimeDiffInHours(event.start, event.end);

	const eventDay = event.start.getDay();

	const top = Math.min(startHour * hourHeight, maxBoxHeight);
	const actualHeight = hourHeight * durationHours;
	return {
		top: `${top}px`,
		width: `${dayWidth}%`,
		left: `${eventDay * dayWidth}%`,
		height: `${Math.min(actualHeight, maxBoxHeight - top)}px`,
	};
};

export function SingleWeekCalendar(props: SingleWeekCalendarProps) {
	const { getActiveDate, changeCalendarDay, setCalendar, setEditEvent } = useCalendar();
	const params = useParams();
	const { data: eventsRes } = useGetCalendarEventsQuery(params.workspaceId as string);
	const rawEvents = eventsRes?.data || [];

	const events: CalendarEventBox[] = rawEvents.map((event) => ({
		id: event.id,
		title: event.name,
		start: new Date(event.start_time),
		end: new Date(event.end_time),
	}));

	const weekStart = startOfWeek(getActiveDate());
	const daysInWeek = eachDayOfInterval({ start: weekStart, end: addDays(weekStart, 6) });

	function openAddEvent(hour: number, day: Date) {
		setCalendar((prev) => ({ ...prev, day: day.getDate(), hour: hour, minute: 0, addEditModalOpen: true }));
	}

	function handleClick(e: MouseEvent<HTMLDivElement>, hour: number) {
		e.stopPropagation();
		const target = e.target as HTMLDivElement;
		const bounds = target.getBoundingClientRect();
		const clickX = e.clientX - bounds.left;

		const dayOfWeek = Math.floor(clickX / (bounds.width / 7));
		openAddEvent(hour, daysInWeek[dayOfWeek]);
	}

	return (
		<div className='grid-rows-24 relative ml-14 grid grid-cols-7 pb-12'>
			{daysInWeek.map((day) => {
				return (
					<div key={day.toString()} className='col-span-1 flex flex-col items-center justify-center gap-1 pb-2 text-center'>
						<button type='button' className='font-semibold' onClick={() => changeCalendarDay(day.getDate())}>
							{format(day, 'EEE')}
						</button>
						<div
							role='button'
							tabIndex={0}
							onKeyDown={activateOnKey(() => changeCalendarDay(day.getDate()))}
							onClick={() => changeCalendarDay(day.getDate())}
							className={cn(
								'flex h-8 w-8 cursor-pointer items-center justify-center rounded-full ring-1',
								isSameDay(day, getActiveDate()) ? 'bg-primary text-white ring-primary hover:bg-primaryDark' : 'ring-disabled hover:bg-primaryLight hover:ring-primaryLight'
							)}
						>
							{format(day, 'd')}
						</div>
					</div>
				);
			})}

			{[...Array(24)].map((_, hour) => (
				<div
					key={hour}
					role='button'
					tabIndex={0}
					onKeyDown={activateOnKey(() => openAddEvent(hour, getActiveDate()))}
					onClick={(e) => handleClick(e, hour)}
					className='col-span-7 row-span-1 -ml-14 box-border border-t px-2 py-2.5 text-xs text-disabled'
				>
					{`${hour}:00`}
				</div>
			))}

			{events.map((event) => (
				<div
					key={`${event.id}-${event.start.toISOString()}`}
					role='button'
					tabIndex={0}
					onKeyDown={activateOnKey(() => setEditEvent(rawEvents.find((ev) => ev.id === event.id)!))}
					onClick={(e) => {
						e.stopPropagation();
						setEditEvent(rawEvents.find((ev) => ev.id === event.id)!);
					}}
					className='absolute cursor-pointer overflow-hidden rounded bg-blue-400 p-2 text-white'
					style={getEventStyles(event)}
				>
					{event.title}
				</div>
			))}
		</div>
	);
}
