import { useParams } from '@tanstack/react-router';

import { useGetCalendarEventsQuery } from '@/api/calendar/clients';
import { useCalendar } from '@/hooks/calendar';
import { useDateLocale } from '@/hooks/dateLocale';
import { CalendarEvent } from '@/utils/types';
import { format } from 'date-fns';
import { useTranslation } from 'react-i18next';
import { CalendarEmptyState } from './calendarEmptyState';

// A chronological list of the visible range, grouped by day.
export function AgendaCalendar() {
	const { t } = useTranslation();
	const locale = useDateLocale();
	const params = useParams({ strict: false });
	const { setEditEvent } = useCalendar();
	const { data: eventsRes } = useGetCalendarEventsQuery(params.workspaceId as string);
	const events = [...(eventsRes?.data || [])].sort((a, b) => new Date(a.start_time).getTime() - new Date(b.start_time).getTime());

	if (events.length === 0) return <CalendarEmptyState />;

	const groups: Array<{ day: string; events: CalendarEvent[] }> = [];
	for (const event of events) {
		const day = format(new Date(event.start_time), 'PPPP', { locale });
		const last = groups[groups.length - 1];
		if (last && last.day === day) last.events.push(event);
		else groups.push({ day, events: [event] });
	}

	return (
		<div className='flex flex-col gap-6 pb-12'>
			{groups.map((group) => (
				<section key={group.day} className='flex flex-col gap-2'>
					<h2 className='text-sm font-semibold text-gray-500 uppercase'>{group.day}</h2>
					{group.events.map((event) => (
						<button
							key={`${event.id}-${event.start_time}`}
							type='button'
							onClick={() => setEditEvent(event)}
							className='hover:ring-primary focus-visible:outline-primary flex w-full items-center gap-3 rounded-md border-l-4 border-blue-600 bg-white p-3 text-start shadow-xs ring-1 ring-gray-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2'
							style={{ borderLeftColor: event.color || undefined }}
						>
							<span className='w-20 shrink-0 text-sm text-gray-500'>
								{event.is_all_day ? t('All day') : format(new Date(event.start_time), 'p', { locale })}
							</span>
							<span className='flex-1 truncate font-medium'>{event.name}</span>
							{event.location ? <span className='@vsm:block hidden truncate text-sm text-gray-500'>{event.location}</span> : null}
						</button>
					))}
				</section>
			))}
		</div>
	);
}
