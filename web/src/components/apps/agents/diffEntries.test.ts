import { describe, expect, it } from 'vitest';
import { diffEntries, renderDiffValue } from './diffEntries';

describe('diffEntries', () => {
	it('lists the proposed fields of an object', () => {
		expect(diffEntries({ title: 'Follow up', done: false })).toEqual([
			{ key: 'title', value: 'Follow up' },
			{ key: 'done', value: false },
		]);
	});

	it('has no rows for arrays, scalars or nothing', () => {
		expect(diffEntries([1, 2])).toEqual([]);
		expect(diffEntries('text')).toEqual([]);
		expect(diffEntries(null)).toEqual([]);
		expect(diffEntries(undefined)).toEqual([]);
	});
});

describe('renderDiffValue', () => {
	it('renders objects as JSON and empty values as a dash', () => {
		expect(renderDiffValue({ a: 1 })).toBe('{"a":1}');
		expect(renderDiffValue(null)).toBe('-');
		expect(renderDiffValue('x')).toBe('x');
	});
});
