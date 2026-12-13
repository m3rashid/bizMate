import { expect, originOf, test } from './fixtures';
import { request as playwrightRequest } from '@playwright/test';

test.describe('session security', () => {
	test('@core the session cookie is HttpOnly, Secure and SameSite=Lax', async ({ fixtures, baseURL }) => {
		const api = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		try {
			const login = await api.post('/api/auth/login', {
				data: { email: fixtures.users.owner.email, password: fixtures.users.owner.password },
			});
			expect(login.ok()).toBeTruthy();

			const cookie = (await api.storageState()).cookies.find((c) => c.name === 'token');
			expect(cookie, 'the login must set the token cookie').toBeTruthy();
			expect(cookie!.httpOnly).toBe(true);
			expect(cookie!.secure).toBe(true);
			expect(cookie!.sameSite).toBe('Lax');
		} finally {
			await api.dispose();
		}
	});

	test('@core logout is a POST and is CSRF-checked', async ({ fixtures, baseURL }) => {
		const api = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		try {
			const login = await api.post('/api/auth/login', {
				data: { email: fixtures.users.owner.email, password: fixtures.users.owner.password },
			});
			expect(login.ok()).toBeTruthy();

			// a GET must never end the session (an <img src> cannot log the user out)
			await api.get('/api/auth/logout');
			expect((await api.get('/api/auth/account')).status()).toBe(200);

			// a foreign Origin cannot post the logout either
			const foreign = await playwrightRequest.newContext({
				baseURL,
				ignoreHTTPSErrors: true,
				storageState: await api.storageState(),
				extraHTTPHeaders: { Origin: 'https://evil.example' },
			});
			try {
				expect((await foreign.post('/api/auth/logout')).status()).toBe(403);
			} finally {
				await foreign.dispose();
			}
			expect((await api.get('/api/auth/account')).status()).toBe(200);

			// the same-origin POST is the only way out
			expect((await api.post('/api/auth/logout')).status()).toBe(200);
			expect((await api.get('/api/auth/account')).status()).toBe(401);
		} finally {
			await api.dispose();
		}
	});
});
