import { safeParseNumber } from '@/utils/helpers';
import { getWeek, getWeekYear } from 'date-fns';

const weekOptions = { weekStartsOn: 0, firstWeekContainsDate: 1 } as const;

export const calendarViewTypes = ['month', 'week', 'day'] as const;
export type CalendarViewType = (typeof calendarViewTypes)[number];

export type CalendarPossibleQueryParams = {
	year?: string;
	month?: string;
	week?: string;
	day?: string;
	view?: CalendarViewType;
};

export type CalendarParamsReturnType = {
	view: CalendarViewType;
	day: number;
	month: number;
	week: number;
	year: number;
};

export const defaultToday: CalendarParamsReturnType = {
	view: 'week',
	day: new Date().getDate(),
	month: new Date().getMonth(),
	week: getWeek(new Date(), weekOptions),
	year: new Date().getFullYear(),
};

export function getCalendarParams(params: CalendarPossibleQueryParams): CalendarParamsReturnType {
	return {
		view: params.view && calendarViewTypes.includes(params.view) ? params.view : defaultToday.view,
		day: safeParseNumber(params.day, defaultToday.day),
		month: safeParseNumber(params.month, defaultToday.month),
		week: safeParseNumber(params.week, defaultToday.week),
		year: safeParseNumber(params.year, defaultToday.year),
	};
}

export type CalendarParams =
	| { view: 'month'; year?: number; month?: number }
	| { view: 'week'; year?: number; week?: number; month?: number; day?: number }
	| { view: 'day'; year?: number; month?: number; day?: number };

export function getCalendarUrlQuery(calendarParams: CalendarParams) {
	const year = calendarParams.year ?? defaultToday.year;
	if (calendarParams.view === 'month') {
		const month = calendarParams.month ?? defaultToday.month;
		return `view=month&year=${year}&month=${month + 1}`;
	}

	if (calendarParams.view === 'week') {
		const week = calendarParams.week ?? defaultToday.week;
		const month = calendarParams.month ?? defaultToday.month;
		const day = calendarParams.day ?? defaultToday.day;
		const weekYear = getCalendarWeekParams(new Date(year, month, day)).year;
		return `view=week&year=${weekYear}&week=${week}`;
	}

	if (calendarParams.view === 'day') {
		const month = calendarParams.month ?? defaultToday.month;
		const day = calendarParams.day ?? defaultToday.day;
		return `view=day&year=${year}&month=${month + 1}&day=${day}`;
	}
}

export function getCalendarWeekParams(date: Date) {
	return { year: getWeekYear(date, weekOptions), week: getWeek(date, weekOptions) };
}
