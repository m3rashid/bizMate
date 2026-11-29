import { describe, expect, it } from 'vitest';
import { getApiErrorMessage } from './config';

describe('getApiErrorMessage', () => {
	it('extracts the backend message from an axios error response', () => {
		const err = { isAxiosError: true, response: { data: { message: 'Workspace not found' } } };
		expect(getApiErrorMessage(err)).toBe('Workspace not found');
	});

	it('falls back when the axios error has no response body', () => {
		const err = { isAxiosError: true };
		expect(getApiErrorMessage(err)).toBe('Something went wrong, please try again');
	});

	it('falls back for non-axios errors', () => {
		expect(getApiErrorMessage(new Error('boom'))).toBe('Something went wrong, please try again');
	});

	it('uses the provided fallback', () => {
		const err = { isAxiosError: true };
		expect(getApiErrorMessage(err, 'Failed to logout')).toBe('Failed to logout');
	});
});
