import { joinPhoneValue, splitPhoneValue } from '@/utils/phone';
import { describe, expect, it } from 'vitest';

const extensions = ['+91', '+1'];

describe('splitPhoneValue', () => {
	it('keeps every digit after a known extension', () => {
		expect(splitPhoneValue('+91 98765 43210', extensions, '+91')).toEqual({ ext: '+91', number: '98765 43210' });
		expect(splitPhoneValue('+1 555 0100', extensions, '+91')).toEqual({ ext: '+1', number: '555 0100' });
	});

	it('keeps a value without a known extension whole', () => {
		expect(splitPhoneValue('9876543210', extensions, '+91')).toEqual({ ext: '+91', number: '9876543210' });
		expect(splitPhoneValue('+44 20 7946 0958', extensions, '+1')).toEqual({ ext: '+1', number: '+44 20 7946 0958' });
	});

	it('treats an empty value as no number', () => {
		expect(splitPhoneValue('', extensions, '+91')).toEqual({ ext: '+91', number: '' });
		expect(splitPhoneValue('   ', extensions, '+1')).toEqual({ ext: '+1', number: '' });
	});
});

describe('joinPhoneValue', () => {
	it('submits nothing when no number was typed', () => {
		expect(joinPhoneValue('', '+91')).toBe('');
		expect(joinPhoneValue('   ', '+91')).toBe('');
	});

	it('joins extension and number otherwise', () => {
		expect(joinPhoneValue('9876543210', '+91')).toBe('+91 9876543210');
	});
});
