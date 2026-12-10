import { safeParseNumber } from '@/utils/helpers';
import { endOfDay, endOfMonth, endOfWeek, getWeek, getWeekYear, startOfDay, startOfMonth, startOfWeek } from 'date-fns';

const weekOptions = { weekStartsOn: 0, firstWeekContainsDate: 1 } as const;

export const calendarViewTypes = ['month', 'week', 'day', 'agenda'] as const;
export type CalendarViewType = (typeof calendarViewTypes)[number];

export type CalendarPossibleQueryParams = {
	year?: string;
	month?: string;
	day?: string;
	view?: CalendarViewType;
};

export type CalendarParamsReturnType = {
	view: CalendarViewType;
	day: number;
	month: number;
	year: number;
};

export const defaultToday: CalendarParamsReturnType = {
	view: 'week',
	day: new Date().getDate(),
	month: new Date().getMonth(),
	year: new Date().getFullYear(),
};

export function getCalendarParams(params: CalendarPossibleQueryParams): CalendarParamsReturnType {
	return {
		view: params.view && calendarViewTypes.includes(params.view) ? params.view : defaultToday.view,
		day: safeParseNumber(params.day, defaultToday.day),
		month: safeParseNumber(params.month, defaultToday.month),
		year: safeParseNumber(params.year, defaultToday.year),
	};
}

export type CalendarParams =
	| { view: 'month'; year?: number; month?: number }
	| { view: 'week'; year?: number; month?: number; day?: number }
	| { view: 'day'; year?: number; month?: number; day?: number }
	| { view: 'agenda'; year?: number; month?: number; day?: number };

export function getCalendarUrlQuery(calendarParams: CalendarParams) {
	const year = calendarParams.year ?? defaultToday.year;
	const month = calendarParams.month ?? defaultToday.month;
	const day = 'day' in calendarParams ? (calendarParams.day ?? defaultToday.day) : defaultToday.day;
	const activeDate = new Date(year, month, day);

	// send the exact local-time window: the server's UTC day/week would drop
	// events that fall near midnight in the user's timezone
	let start = startOfDay(activeDate);
	let end = endOfDay(activeDate);
	let viewQuery = `view=day&year=${year}&month=${month + 1}&day=${day}`;
	// the agenda lists the month range; there is no /agenda API route
	if (calendarParams.view === 'month' || calendarParams.view === 'agenda') {
		start = startOfWeek(startOfMonth(activeDate));
		end = endOfWeek(endOfMonth(activeDate));
		viewQuery = `view=month&year=${year}&month=${month + 1}`;
	} else if (calendarParams.view === 'week') {
		start = startOfWeek(activeDate);
		end = endOfWeek(activeDate);
		const { year: weekYear, week } = getCalendarWeekParams(activeDate);
		viewQuery = `view=week&year=${weekYear}&week=${week}`;
	}

	return `${viewQuery}&start=${encodeURIComponent(start.toISOString())}&end=${encodeURIComponent(end.toISOString())}`;
}

export function getCalendarWeekParams(date: Date) {
	return { year: getWeekYear(date, weekOptions), week: getWeek(date, weekOptions) };
}
