import { buildRepeatRule, parseRepeatRule } from '@/utils/recurrence';
import { describe, expect, it } from 'vitest';

describe('parseRepeatRule', () => {
	it('reads the editable parts', () => {
		expect(parseRepeatRule('FREQ=WEEKLY;INTERVAL=2;UNTIL=20261231T235959Z')).toEqual({
			frequency: 'WEEKLY',
			interval: '2',
			until: '2026-12-31',
		});
	});

	it('defaults an empty rule', () => {
		expect(parseRepeatRule('')).toEqual({ frequency: '', interval: '1', until: '' });
	});
});

describe('buildRepeatRule', () => {
	it('keeps the parts the builder does not edit', () => {
		expect(buildRepeatRule('WEEKLY', '1', '', 'FREQ=WEEKLY;BYDAY=MO,WE;COUNT=10')).toBe('FREQ=WEEKLY;BYDAY=MO,WE;COUNT=10');
	});

	it('applies the edited parts', () => {
		expect(buildRepeatRule('DAILY', '3', '2026-01-31', 'FREQ=WEEKLY;BYDAY=MO')).toBe('FREQ=DAILY;BYDAY=MO;INTERVAL=3;UNTIL=20260131T235959Z');
	});

	it('drops COUNT when an end date is set', () => {
		expect(buildRepeatRule('WEEKLY', '1', '2026-01-31', 'FREQ=WEEKLY;COUNT=10')).toBe('FREQ=WEEKLY;UNTIL=20260131T235959Z');
	});

	it('is empty when the event does not repeat', () => {
		expect(buildRepeatRule('', '1', '', 'FREQ=WEEKLY;BYDAY=MO')).toBe('');
	});
});
