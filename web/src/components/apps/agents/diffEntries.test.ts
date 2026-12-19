import { describe, expect, it } from 'vitest';
import { diffEntries, humanizeKey } from './diffEntries';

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

describe('humanizeKey', () => {
	it('turns JSON field names into words', () => {
		expect(humanizeKey('form_body')).toBe('Form body');
		expect(humanizeKey('project_id')).toBe('Project ID');
		expect(humanizeKey('id')).toBe('ID');
		expect(humanizeKey('title')).toBe('Title');
	});
});
