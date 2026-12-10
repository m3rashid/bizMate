import { getCalendarUrlQuery, getCalendarWeekParams } from './calendarHelpers';
import { describe, expect, it } from 'vitest';

// the local-time window follows the view parameters, so only the stable part
// is asserted exactly here
function viewQuery(query: string) {
	return query.split('&start=')[0];
}

describe('calendar API parameters', () => {
	it('converts UI months to the API month numbering', () => {
		expect(viewQuery(getCalendarUrlQuery({ view: 'month', year: 2026, month: 0 }))).toBe('view=month&year=2026&month=1');
		expect(viewQuery(getCalendarUrlQuery({ view: 'day', year: 2026, month: 11, day: 4 }))).toBe('view=day&year=2026&month=12&day=4');
	});

	it('uses the API Sunday-week convention at year boundaries', () => {
		expect(getCalendarWeekParams(new Date(2026, 0, 1))).toEqual({ year: 2026, week: 1 });
		expect(getCalendarWeekParams(new Date(2020, 11, 31))).toEqual({ year: 2021, week: 1 });
		expect(viewQuery(getCalendarUrlQuery({ view: 'week', year: 2020, month: 11, day: 31 }))).toBe('view=week&year=2021&week=1');
	});

	it('derives the requested week from the displayed date', () => {
		expect(viewQuery(getCalendarUrlQuery({ view: 'week', year: 2026, month: 0, day: 5 }))).toBe('view=week&year=2026&week=2');
		expect(viewQuery(getCalendarUrlQuery({ view: 'week', year: 2026, month: 0, day: 12 }))).toBe('view=week&year=2026&week=3');
	});

	it('sends the exact local-time window the view shows', () => {
		const query = getCalendarUrlQuery({ view: 'day', year: 2026, month: 11, day: 10 });
		const params = new URLSearchParams(query);
		const start = new Date(params.get('start')!);
		const end = new Date(params.get('end')!);
		expect(start.getDate()).toBe(10);
		expect(start.getHours()).toBe(0);
		expect(end.getDate()).toBe(10);
		expect(end.getHours()).toBe(23);
	});
});
