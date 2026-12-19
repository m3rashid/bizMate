import { describe, expect, it } from 'vitest';
import { loginHref, safeNextAppPath } from './authRedirect';

const origin = 'http://localhost:3000';

describe('safeNextAppPath', () => {
	it('keeps an /app path with its search', () => {
		expect(safeNextAppPath('/app?inviteToken=abc', origin)).toBe('/app?inviteToken=abc');
		expect(safeNextAppPath('/app/1111/tasks?task=2', origin)).toBe('/app/1111/tasks?task=2');
	});

	it('does not follow a next path outside /app', () => {
		expect(safeNextAppPath('https://evil.example/app', origin)).toBeNull();
		expect(safeNextAppPath('/app/../../evil', origin)).toBeNull();
		expect(safeNextAppPath('/auth/login', origin)).toBeNull();
		expect(safeNextAppPath(null, origin)).toBeNull();
	});
});

describe('loginHref', () => {
	it('keeps the invite link when sending a logged-out invitee to login', () => {
		expect(loginHref('/app?inviteToken=abc')).toBe('/auth/login?next=%2Fapp%3FinviteToken%3Dabc');
	});
});
