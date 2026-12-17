'use client';

import { AgendaCalendar } from './agenda';
import { SingleDayCalendar } from './singleDay';
import { SingleMonthCalendar } from './singleMonth';
import { SingleWeekCalendar } from './singleWeek';
import { useCalendar } from '@/hooks/calendar';
import { CalendarViewType } from '@/hooks/calendarHelpers';
import { ReactNode, useMemo } from 'react';

export type FullSizeCalendarProps = {};

export function FullSizeCalendar() {
	const { calendar } = useCalendar();

	const calenderPerView: Record<CalendarViewType, ReactNode> = useMemo(
		() => ({ month: <SingleMonthCalendar />, week: <SingleWeekCalendar />, day: <SingleDayCalendar />, agenda: <AgendaCalendar /> }),
		[]
	);

	// stable gutter: the scrollbar must not shift the grid when it appears
	return (
		<div className='@vsm:p-3 @vsm:pt-0 @vsm:pb-8 grow [scrollbar-gutter:stable] overflow-auto p-2 pt-0 pb-8 shadow-xs'>
			{calenderPerView[calendar.view]}
		</div>
	);
}
