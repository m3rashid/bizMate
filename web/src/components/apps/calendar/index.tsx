import { useParams } from '@tanstack/react-router';

import { AddEditEvent } from './addEditEvent';
import { CalendarHeader } from './calendarHeader';
import { FullSizeCalendar } from './fullCalendar';
import { LeftCalendarSidebar } from './leftCalendarSidebar';
import { CalendarProvider } from '@/hooks/calendar';
import { CalendarParamsReturnType } from '@/hooks/calendarHelpers';

export type FullSizeCalendarProps = CalendarParamsReturnType & {};

export function Calendar(params: CalendarParamsReturnType & { currentUserId: string }) {
	const routeParams = useParams({ strict: false });
	const viewedUserId = typeof routeParams.userId === 'string' ? routeParams.userId : '';
	// a teammate's calendar is read-only: all you can do there is look
	const readOnly = viewedUserId !== '' && viewedUserId !== params.currentUserId;

	return (
		<CalendarProvider initialParams={{ view: params.view, day: params.day, month: params.month, year: params.year, readOnly }}>
			<AddEditEvent readOnly={readOnly} currentUserId={params.currentUserId} />
			<CalendarHeader readOnly={readOnly} />

			<div className='@vsm:flex-row flex h-full flex-col gap-4'>
				<LeftCalendarSidebar />
				<FullSizeCalendar />
			</div>
		</CalendarProvider>
	);
}
