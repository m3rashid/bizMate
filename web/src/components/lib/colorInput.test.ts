import { normalizeHex } from '@/utils/color';
import { describe, expect, it } from 'vitest';

describe('normalizeHex', () => {
	it('keeps a full hex color and lowercases it', () => {
		expect(normalizeHex('#F48A8A')).toBe('#f48a8a');
		expect(normalizeHex('2563eb')).toBe('#2563eb');
	});

	it('expands shorthand hex', () => {
		expect(normalizeHex('#abc')).toBe('#aabbcc');
		expect(normalizeHex('ABC')).toBe('#aabbcc');
	});

	it('falls back for invalid values', () => {
		expect(normalizeHex('not-a-color')).toBe('#000000');
		expect(normalizeHex('', '#123456')).toBe('#123456');
	});
});
