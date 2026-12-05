import { getCookieLanguage } from './locale';
import { describe, expect, it } from 'vitest';

describe('getCookieLanguage', () => {
	it('reads supported locales from cookies', () => {
		expect(getCookieLanguage('session=abc; bizmate-locale=hi')).toBe('hi');
		expect(getCookieLanguage('bizmate-locale=en')).toBe('en');
	});

	it('ignores missing and unsupported locales', () => {
		expect(getCookieLanguage('session=abc')).toBeUndefined();
		expect(getCookieLanguage('bizmate-locale=fr')).toBeUndefined();
	});
});
