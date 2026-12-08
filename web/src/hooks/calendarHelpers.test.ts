import { getCalendarUrlQuery, getCalendarWeekParams } from './calendarHelpers';
import { describe, expect, it } from 'vitest';

describe('calendar API parameters', () => {
	it('converts UI months to the API month numbering', () => {
		expect(getCalendarUrlQuery({ view: 'month', year: 2026, month: 0 })).toBe('view=month&year=2026&month=1');
		expect(getCalendarUrlQuery({ view: 'day', year: 2026, month: 11, day: 4 })).toBe('view=day&year=2026&month=12&day=4');
	});

	it('uses the API Sunday-week convention at year boundaries', () => {
		expect(getCalendarWeekParams(new Date(2026, 0, 1))).toEqual({ year: 2026, week: 1 });
		expect(getCalendarWeekParams(new Date(2020, 11, 31))).toEqual({ year: 2021, week: 1 });
		expect(getCalendarUrlQuery({ view: 'week', year: 2020, month: 11, day: 31 })).toBe('view=week&year=2021&week=1');
	});

	it('derives the requested week from the displayed date', () => {
		expect(getCalendarUrlQuery({ view: 'week', year: 2026, month: 0, day: 5 })).toBe('view=week&year=2026&week=2');
		expect(getCalendarUrlQuery({ view: 'week', year: 2026, month: 0, day: 12 })).toBe('view=week&year=2026&week=3');
	});
});
