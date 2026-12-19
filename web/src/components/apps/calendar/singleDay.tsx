import { useParams } from '@tanstack/react-router';

import { useGetCalendarEventsQuery, useUpdateCalendarEventMutation } from '@/api/calendar/clients';
import { useGetTasks } from '@/api/tasks/client';
import { CalendarEmptyState } from './calendarEmptyState';
import { useCalendar } from '@/hooks/calendar';
import { useDateLocale } from '@/hooks/dateLocale';
import { useTranslation } from 'react-i18next';
import { activateOnKey } from '@/utils/helpers';
import { CalendarEvent } from '@/utils/types';
import { endOfDay, format, isSameDay, startOfDay } from 'date-fns';
import { useState } from 'react';
import Link from '@/components/lib/link';

const hourHeight = 36.9;
const maxBoxHeight = 24 * hourHeight;

export function SingleDayCalendar() {
	const { getActiveDate, setCalendar, setEditEvent } = useCalendar();
	const locale = useDateLocale();
	const { t } = useTranslation();
	const params = useParams({ strict: false });
	const workspaceId = params.workspaceId as string;
	const { data: eventsRes } = useGetCalendarEventsQuery(workspaceId);
	const rawEvents = eventsRes?.data || [];
	const updateEvent = useUpdateCalendarEventMutation(workspaceId);

	const activeDate = getActiveDate();
	const dayEvents = rawEvents.filter((event) => isSameDay(new Date(event.start_time), activeDate));
	const { data: tasksRes } = useGetTasks(workspaceId, {
		dueFrom: startOfDay(activeDate).toISOString(),
		dueTo: endOfDay(activeDate).toISOString(),
		limit: 100,
	});
	const dayTasks = tasksRes?.data.docs || [];

	const [dragSelection, setDragSelection] = useState<{ startHour: number; endHour: number } | null>(null);
	const [draggedEventId, setDraggedEventId] = useState<string | null>(null);

	if (dayEvents.length === 0 && dayTasks.length === 0) return <CalendarEmptyState />;

	function openRange(startHour: number, endHour: number) {
		setCalendar((prev) => ({ ...prev, hour: startHour, endHour, minute: 0, addEditModalOpen: true }));
	}

	function handleMouseUp() {
		if (dragSelection) {
			const startHour = Math.min(dragSelection.startHour, dragSelection.endHour);
			const endHour = Math.max(dragSelection.startHour, dragSelection.endHour);
			if (endHour > startHour) openRange(startHour, endHour + 1);
		}
		setDragSelection(null);
	}

	function moveEvent(event: CalendarEvent, hour: number) {
		const start = new Date(event.start_time);
		const duration = new Date(event.end_time).getTime() - start.getTime();
		const moved = new Date(start);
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
			edit_scope: event.recurrence_rule ? 'this' : undefined,
			occurrence_time: event.recurrence_rule ? new Date(event.start_time).toISOString() : undefined,
		});
	}

	function handleDrop(e: React.DragEvent<HTMLDivElement>, hour: number) {
		e.preventDefault();
		const dragged = rawEvents.find((event) => event.id === draggedEventId);
		if (dragged) moveEvent(dragged, hour);
		setDraggedEventId(null);
	}

	const selectionStart = dragSelection ? Math.min(dragSelection.startHour, dragSelection.endHour) : 0;
	const selectionEnd = dragSelection ? Math.max(dragSelection.startHour, dragSelection.endHour) : 0;

	return (
		<div className='ms-14 pb-12'>
			<div className='flex items-center gap-2 pb-2'>
				<div className='bg-primary flex h-7 w-7 items-center justify-center rounded-full text-white'>{format(activeDate, 'd')}</div>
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

			<div className='relative' onMouseUp={handleMouseUp} onMouseLeave={() => setDragSelection(null)}>
				{/* hour labels live in the left gutter, outside the event layer */}
				<div className='pointer-events-none absolute top-0 -left-14 w-14'>
					{[...Array(24)].map((_, hour) => (
						<div key={hour} style={{ height: hourHeight }} className='text-disabled pe-1 text-end text-xs'>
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
						onKeyDown={activateOnKey(() => openRange(hour, hour + 1))}
						onClick={() => openRange(hour, hour + 1)}
						onMouseDown={(e) => {
							e.preventDefault();
							setDragSelection({ startHour: hour, endHour: hour });
						}}
						onMouseEnter={() => setDragSelection((prev) => (prev ? { ...prev, endHour: hour } : prev))}
						onDragOver={(e) => e.preventDefault()}
						onDrop={(e) => handleDrop(e, hour)}
						style={{ height: hourHeight }}
						className='box-border border-t'
					/>
				))}

				{dragSelection && selectionEnd > selectionStart ? (
					<div
						className='bg-primary/20 ring-primary pointer-events-none absolute left-0 w-full rounded ring-1'
						style={{ top: `${selectionStart * hourHeight}px`, height: `${(selectionEnd - selectionStart + 1) * hourHeight}px` }}
					/>
				) : null}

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
							draggable
							onDragStart={() => setDraggedEventId(event.id)}
							onDragEnd={() => setDraggedEventId(null)}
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
