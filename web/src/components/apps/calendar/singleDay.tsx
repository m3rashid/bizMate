'use client';

import { useGetCalendarEventsQuery } from '@/api/calendar/clients';
import { useCalendar } from '@/hooks/calendar';
import { activateOnKey } from '@/utils/helpers';
import { format, isSameDay } from 'date-fns';
import { MouseEvent } from 'react';
import { useParams } from 'next/navigation';

export type SingleDayCalendarProps = {};

const hourHeight = 36.9;
const maxBoxHeight = 24 * hourHeight;

export function SingleDayCalendar(props: SingleDayCalendarProps) {
	const { getActiveDate, setCalendar, setEditEvent } = useCalendar();
	const params = useParams();
	const { data: eventsRes } = useGetCalendarEventsQuery(params.workspaceId as string);
	const rawEvents = eventsRes?.data || [];

	const activeDate = getActiveDate();
	const dayEvents = rawEvents.filter((event) => isSameDay(new Date(event.start_time), activeDate));

	function openAddEvent(hour: number) {
		setCalendar((prev) => ({ ...prev, hour, minute: 0, addEditModalOpen: true }));
	}

	function handleClick(e: MouseEvent<HTMLDivElement>, hour: number) {
		e.stopPropagation();
		openAddEvent(hour);
	}

	return (
		<div className='grid-rows-24 relative ml-14 pb-12'>
			<div className='flex items-center gap-2 pb-2'>
				<div className='flex h-7 w-7 items-center justify-center rounded-full bg-primary text-white'>{format(activeDate, 'd')}</div>
				<h3 className='font-semibold'>{format(activeDate, 'EEEE, dd MMMM yyyy')}</h3>
			</div>

			{[...Array(24)].map((_, hour) => (
				<div
					key={hour}
					role='button'
					tabIndex={0}
					onKeyDown={activateOnKey(() => openAddEvent(hour))}
					onClick={(e) => handleClick(e, hour)}
					className='col-span-7 row-span-1 -ml-14 box-border border-t px-2 py-2.5 text-xs text-disabled'
				>
					{`${hour}:00`}
				</div>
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
						}}
					>
						{event.name}
					</div>
				);
			})}
		</div>
	);
}
