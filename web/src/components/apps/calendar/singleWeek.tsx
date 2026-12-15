'use client';

import { useGetCalendarEventsQuery, useUpdateCalendarEventMutation } from '@/api/calendar/clients';
import { CalendarEmptyState } from './calendarEmptyState';
import { useCalendar } from '@/hooks/calendar';
import { useDateLocale } from '@/hooks/dateLocale';
import { useTranslation } from 'react-i18next';
import { activateOnKey, cn } from '@/utils/helpers';
import { CalendarEvent } from '@/utils/types';
import { addDays, eachDayOfInterval, format, isSameDay, startOfWeek } from 'date-fns';
import { useParams } from 'next/navigation';
import { MouseEvent, useState } from 'react';

type CalendarEventBox = {
	id: string;
	title: string;
	start: Date;
	end: Date;
	color: string | null;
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

export function SingleWeekCalendar() {
	const { getActiveDate, changeCalendarDay, setCalendar, setEditEvent } = useCalendar();
	const locale = useDateLocale();
	const { t } = useTranslation();
	const params = useParams();
	const workspaceId = params.workspaceId as string;
	const { data: eventsRes } = useGetCalendarEventsQuery(workspaceId);
	const rawEvents = eventsRes?.data || [];
	const updateEvent = useUpdateCalendarEventMutation(workspaceId);

	// dragging across the hour grid creates an event; dragging an event chip
	// moves it to the day and hour it is dropped on
	const [dragSelection, setDragSelection] = useState<{ startHour: number; endHour: number; day: Date } | null>(null);
	const [draggedEventId, setDraggedEventId] = useState<string | null>(null);

	const events: CalendarEventBox[] = rawEvents.map((event) => ({
		id: event.id,
		title: event.name,
		start: new Date(event.start_time),
		end: new Date(event.end_time),
		color: event.color ?? null,
	}));

	if (events.length === 0) return <CalendarEmptyState />;

	const weekStart = startOfWeek(getActiveDate());
	const daysInWeek = eachDayOfInterval({ start: weekStart, end: addDays(weekStart, 6) });

	function dayFromPointer(e: { clientX: number; currentTarget: HTMLDivElement }) {
		const bounds = e.currentTarget.getBoundingClientRect();
		const dayOfWeek = Math.floor((e.clientX - bounds.left) / (bounds.width / 7));
		return daysInWeek[Math.min(Math.max(dayOfWeek, 0), 6)];
	}

	function openRange(startHour: number, endHour: number, day: Date) {
		setCalendar((prev) => ({
			...prev,
			day: day.getDate(),
			month: day.getMonth(),
			year: day.getFullYear(),
			hour: startHour,
			endHour: endHour,
			minute: 0,
			addEditModalOpen: true,
		}));
	}

	function handleMouseDown(e: MouseEvent<HTMLDivElement>, hour: number) {
		e.preventDefault();
		setDragSelection({ startHour: hour, endHour: hour, day: dayFromPointer(e) });
	}

	function handleMouseEnter(e: MouseEvent<HTMLDivElement>, hour: number) {
		// read the event before the updater runs: React can call it after the
		// synthetic event's currentTarget is gone
		const day = dayFromPointer(e);
		setDragSelection((prev) => (prev ? { ...prev, endHour: hour, day } : prev));
	}

	function handleMouseUp() {
		if (dragSelection) {
			const startHour = Math.min(dragSelection.startHour, dragSelection.endHour);
			const endHour = Math.max(dragSelection.startHour, dragSelection.endHour);
			// a plain click opens one hour through the click handler
			if (endHour > startHour) openRange(startHour, endHour + 1, dragSelection.day);
		}
		setDragSelection(null);
	}

	function moveEvent(event: CalendarEvent, day: Date, hour: number) {
		const start = new Date(event.start_time);
		const duration = new Date(event.end_time).getTime() - start.getTime();
		const moved = new Date(day);
		moved.setHours(hour, 0, 0, 0);
		updateEvent.mutate({
			eventId: event.id,
			name: event.name,
			description: event.description ?? undefined,
			is_private: event.is_private ?? false,
			start_time: moved.toISOString(),
			end_time: new Date(moved.getTime() + duration).toISOString(),
			recurrence_rule: event.recurrence_rule ?? undefined,
			location: event.location || '',
			is_all_day: event.is_all_day,
			color: event.color || '',
			attendee_ids: (event.participants || []).map((participant) => participant.user_id),
			// a series occurrence is moved by splitting it, not the whole series
			edit_scope: event.recurrence_rule ? 'this' : undefined,
			occurrence_time: event.recurrence_rule ? new Date(event.start_time).toISOString() : undefined,
		});
	}

	function handleDrop(e: React.DragEvent<HTMLDivElement>, hour: number) {
		e.preventDefault();
		const dragged = rawEvents.find((event) => event.id === draggedEventId);
		if (dragged) moveEvent(dragged, dayFromPointer(e), hour);
		setDraggedEventId(null);
	}

	const selectionStart = dragSelection ? Math.min(dragSelection.startHour, dragSelection.endHour) : 0;
	const selectionEnd = dragSelection ? Math.max(dragSelection.startHour, dragSelection.endHour) : 0;

	return (
		<div className='ml-14 pb-12'>
			<div className='grid grid-cols-7'>
				{daysInWeek.map((day) => {
					return (
						<div key={day.toString()} className='col-span-1 flex flex-col items-center justify-center gap-1 pb-2 text-center'>
							<button type='button' className='font-semibold' onClick={() => changeCalendarDay(day.getDate())}>
								{format(day, 'EEE', { locale })}
							</button>
							<div
								role='button'
								tabIndex={0}
								aria-label={format(day, 'd MMMM yyyy', { locale })}
								onKeyDown={activateOnKey(() => changeCalendarDay(day.getDate()))}
								onClick={() => changeCalendarDay(day.getDate())}
								className={cn(
									'flex h-8 w-8 cursor-pointer items-center justify-center rounded-full ring-1',
									isSameDay(day, getActiveDate())
										? 'bg-primary text-white ring-primary hover:bg-primaryDark'
										: 'ring-disabled hover:bg-primaryLight hover:ring-primaryLight'
								)}
							>
								{format(day, 'd')}
							</div>
						</div>
					);
				})}
			</div>

			<div className='relative' onMouseUp={handleMouseUp} onMouseLeave={() => setDragSelection(null)}>
				{/* hour labels live in the left gutter, outside the event layer */}
				<div className='pointer-events-none absolute top-0 -left-14 w-14'>
					{[...Array(24)].map((_, hour) => (
						<div key={hour} style={{ height: hourHeight }} className='text-disabled pr-1 text-right text-xs'>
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
						onKeyDown={activateOnKey(() => openRange(hour, hour + 1, getActiveDate()))}
						onClick={(e) => openRange(hour, hour + 1, dayFromPointer(e))}
						onMouseDown={(e) => handleMouseDown(e, hour)}
						onMouseEnter={(e) => handleMouseEnter(e, hour)}
						onDragOver={(e) => e.preventDefault()}
						onDrop={(e) => handleDrop(e, hour)}
						style={{ height: hourHeight }}
						className='box-border border-t'
					/>
				))}

				{dragSelection && selectionEnd > selectionStart ? (
					<div
						className='bg-primary/20 ring-primary pointer-events-none absolute rounded ring-1'
						style={{
							top: `${selectionStart * hourHeight}px`,
							height: `${(selectionEnd - selectionStart + 1) * hourHeight}px`,
							left: `${dragSelection.day.getDay() * dayWidth}%`,
							width: `${dayWidth}%`,
						}}
					/>
				) : null}

				{events.map((event) => (
					<div
						key={`${event.id}-${event.start.toISOString()}`}
						role='button'
						tabIndex={0}
						draggable
						onDragStart={() => setDraggedEventId(event.id)}
						onDragEnd={() => setDraggedEventId(null)}
						onKeyDown={activateOnKey(() => setEditEvent(rawEvents.find((ev) => ev.id === event.id)!))}
						onClick={(e) => {
							e.stopPropagation();
							setEditEvent(rawEvents.find((ev) => ev.id === event.id)!);
						}}
						className='absolute cursor-pointer overflow-hidden rounded bg-blue-600 p-2 text-white'
						style={{ ...getEventStyles(event), backgroundColor: event.color || undefined }}
					>
						{event.title}
					</div>
				))}
			</div>
		</div>
	);
}
