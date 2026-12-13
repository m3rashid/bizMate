import { dateLocaleFor, formatDateTime } from './date';
import { describe, expect, it } from 'vitest';

describe('formatDateTime', () => {
	it('uses the one shared timestamp shape', () => {
		expect(formatDateTime(new Date(2026, 11, 10, 17, 28))).toBe('10 Dec 2026, 05:28 PM');
	});

	it('can drop the year and the time', () => {
		expect(formatDateTime(new Date(2026, 11, 10, 17, 28), { year: false })).toBe('10 Dec, 05:28 PM');
		expect(formatDateTime(new Date(2026, 11, 10, 17, 28), { time: false })).toBe('10 Dec 2026');
	});

	it('follows the locale it is given', () => {
		expect(formatDateTime(new Date(2026, 11, 10), { locale: dateLocaleFor('hi') })).toContain('दिस');
		expect(formatDateTime(new Date(2026, 11, 10), { locale: dateLocaleFor('en') })).toContain('Dec');
	});

	it('returns an unparseable value unchanged', () => {
		expect(formatDateTime('not a date')).toBe('not a date');
	});
});

describe('dateLocaleFor', () => {
	it('maps the UI languages to their date-fns locale', () => {
		expect(dateLocaleFor('hi')).toBe(dateLocaleFor('hi-IN'));
		expect(dateLocaleFor('en')).not.toBe(dateLocaleFor('hi'));
		// date-fns ships no Urdu locale, so the app provides one
		expect(formatDateTime(new Date(2026, 11, 10), { locale: dateLocaleFor('ur') })).toContain('دسمبر');
	});
});
