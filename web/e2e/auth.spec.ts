import { randomPassword, registerUser, totpCode } from './accounts';
import { authFile, expect, originOf, test, uniqueSuffix } from './fixtures';
import { tokenFromMailbox } from './mailbox';
import { request as playwrightRequest, type Page } from '@playwright/test';

async function hasSessionCookie(page: Page): Promise<boolean> {
	return (await page.context().cookies()).some((cookie) => cookie.name === 'token');
}

// Auth flows start logged out: the default page fixture has no storage state.
test.describe('registration', () => {
	test('@core a new user registers through the form', async ({ page, fixtures }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const email = `e2e-register-${suffix}@bizmate.test`;

		await page.goto('/auth/register');
		await expect(page.getByRole('heading', { name: 'Register to get started' })).toBeVisible();
		await page.getByLabel(/^Name/).fill(`E2E Register ${suffix}`);
		await page.getByLabel(/^Email/).fill(email);
		await page.getByLabel(/^Password/).fill(fixtures.password);
		// retried while the form has not answered: a click can be lost while the
		// page hydrates. A retried submit only gets the generic duplicate message,
		// which still means the first attempt created the account.
		await expect(async () => {
			await page.getByRole('button', { name: 'Register', exact: true }).click({ timeout: 5_000 });
			await expect(page.getByText(/Account created|If an account with that email exists/)).toBeVisible({ timeout: 5_000 });
		}).toPass({ timeout: 30_000 });

		// registration opens no session: the address must be verified first
		expect(await hasSessionCookie(page)).toBe(false);
		const token = await tokenFromMailbox(email, /verify-email\?token=([^"&\s]+)/);
		await page.goto(`/auth/verify-email?token=${encodeURIComponent(token)}`);
		await expect(page.getByText('Your email address has been verified. You can now log in.')).toBeVisible();

		await page.goto('/auth/login');
		await page.getByLabel(/^Email/).fill(email);
		await page.getByLabel(/^Password/).fill(fixtures.password);
		await expect(async () => {
			if (!(await hasSessionCookie(page))) await page.getByRole('button', { name: 'Login', exact: true }).click({ timeout: 5_000 });
			await expect.poll(() => hasSessionCookie(page), { timeout: 5_000 }).toBe(true);
		}).toPass({ timeout: 30_000 });

		await page.goto('/app');
		await expect(page.getByRole('heading', { name: 'Choose Workspace' })).toBeVisible();
	});

	test('registering an existing email does not confirm the account exists', async ({ page, fixtures }) => {
		await page.goto('/auth/register');
		await page.getByLabel(/^Name/).fill('E2E Duplicate');
		await page.getByLabel(/^Email/).fill(fixtures.users.owner.email);
		await page.getByLabel(/^Password/).fill(fixtures.password);
		await page.getByRole('button', { name: 'Register', exact: true }).click();

		await expect(page.getByText('If an account with that email exists, log in or reset your password')).toBeVisible();
		await expect(page.getByRole('link', { name: 'Log in instead' })).toBeVisible();
	});
});

test.describe('login', () => {
	test('@core a seeded user logs in through the form', async ({ page, fixtures }) => {
		await page.goto('/auth/login');
		await page.getByLabel(/^Email/).fill(fixtures.users.owner.email);
		await page.getByLabel(/^Password/).fill(fixtures.password);
		// retried while there is no session cookie: a click can be lost while the
		// page hydrates
		await expect(async () => {
			if (!(await hasSessionCookie(page))) await page.getByRole('button', { name: 'Login', exact: true }).click({ timeout: 5_000 });
			await expect.poll(() => hasSessionCookie(page), { timeout: 5_000 }).toBe(true);
		}).toPass({ timeout: 30_000 });

		await page.goto('/app');
		await expect(page.getByRole('heading', { name: 'Choose Workspace' })).toBeVisible();
		await expect(page.getByRole('button', { name: fixtures.workspace.name })).toBeVisible();
	});

	test('a wrong password is rejected', async ({ page }, testInfo) => {
		// a throwaway address: a wrong password here can never lock a seeded actor
		const email = `e2e-wrong-password-${uniqueSuffix(testInfo)}@bizmate.test`;
		await page.goto('/auth/login');
		await page.getByLabel(/^Email/).fill(email);
		await page.getByLabel(/^Password/).fill('definitely-not-the-password');
		await page.getByRole('button', { name: 'Login', exact: true }).click();

		// the 401 error toast is cleared by the global 401 interceptor reload, so
		// assert the durable outcome: still on login, no session cookie
		await expect(page.getByRole('heading', { name: 'Login to continue' })).toBeVisible();
		await expect.poll(async () => (await page.context().cookies()).some((cookie) => cookie.name === 'token')).toBe(false);
	});
});

test.describe('logout', () => {
	// Deliberately not the shared storageState: logout revokes the session row,
	// and every test reusing that token would be logged out too.
	test('@core logging out clears the session', async ({ page, fixtures, baseURL }) => {
		const api = await playwrightRequest.newContext({ baseURL, ignoreHTTPSErrors: true });
		const login = await api.post('/api/auth/login', {
			data: { email: fixtures.users.owner.email, password: fixtures.users.owner.password },
		});
		expect(login.ok()).toBeTruthy();
		await page.context().addCookies((await api.storageState()).cookies);
		await api.dispose();

		await page.goto(`/app/${fixtures.workspace.id}`);
		await page.getByRole('button', { name: 'Actions' }).click();
		await page.getByRole('button', { name: 'Logout' }).click();

		await expect.poll(async () => (await page.context().cookies()).some((cookie) => cookie.name === 'token')).toBe(false);

		await page.goto('/app');
		await expect(page).toHaveURL(/\/auth\/login/);
		await expect(page.getByRole('heading', { name: 'Login to continue' })).toBeVisible();
	});
});

test.describe('password recovery', () => {
	test('@core the reset email link sets a new password', async ({ page, fixtures, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const email = `e2e-reset-${suffix}@bizmate.test`;
		const newPassword = `Reset-${suffix}`;
		await registerUser(baseURL, { name: `E2E Reset ${suffix}`, email, password: fixtures.password });

		await page.goto('/auth/forgot-password');
		await page.getByLabel(/^Email/).fill(email);
		await page.getByRole('button', { name: 'Send reset link' }).click();
		await expect(page.getByText('If an account with that email exists, a password reset link has been sent.')).toBeVisible();

		// the real SES email is caught by LocalStack: read the link from it
		const token = await tokenFromMailbox(email, /reset-password\?token=([^"&\s]+)/);
		await page.goto(`/auth/reset-password?token=${encodeURIComponent(token)}`);
		await page.getByLabel(/^New password/).fill(newPassword);
		await page.getByLabel(/^Confirm new password/).fill(newPassword);
		await page.getByRole('button', { name: 'Reset password' }).click();

		await expect(page.getByText('Password reset successfully')).toBeVisible();
		await page.waitForURL(/\/auth\/login/);

		await page.getByLabel(/^Email/).fill(email);
		await page.getByLabel(/^Password/).fill(newPassword);
		await page.getByRole('button', { name: 'Login', exact: true }).click();
		await expect(page.getByText('Successfully Logged in')).toBeVisible();
	});

	test('an invalid reset token shows the expired-link state', async ({ page }) => {
		await page.goto('/auth/reset-password?token=not-a-real-token');
		await page.getByLabel(/^New password/).fill('some-password');
		await page.getByLabel(/^Confirm new password/).fill('some-password');
		await page.getByRole('button', { name: 'Reset password' }).click();

		await expect(page.getByText('This password reset link is invalid or has expired.')).toBeVisible();
	});
});

test.describe('route protection', () => {
	test('opening an app page while logged out redirects to login with a next path', async ({ page, fixtures }) => {
		await page.goto(`/app/${fixtures.workspace.id}/forms?page=1`);

		await expect(page).toHaveURL(/\/auth\/login\?next=/);
		await expect(page.getByRole('heading', { name: 'Login to continue' })).toBeVisible();
	});
});

test.describe('account settings', () => {
	test('a user updates their profile and sees their session', async ({ pageAs, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const user = await registerUser(baseURL, {
			name: `E2E Account ${suffix}`,
			email: `e2e-account-${suffix}@bizmate.test`,
			password: `Account-${suffix}`,
		});
		const page = await pageAs(user.state);

		await page.goto('/app/account');
		await expect(page.getByRole('heading', { name: 'Account Settings' })).toBeVisible();
		await expect(page.getByText('Active sessions')).toBeVisible();

		const renamed = `Renamed ${suffix}`;
		await page.getByLabel(/^Name/).fill(renamed);
		await page.getByRole('button', { name: 'Save changes' }).click();

		await expect
			.poll(async () => {
				const account = await (await page.request.get('/api/auth/account')).json();
				return account.data?.name;
			})
			.toBe(renamed);
	});
});

test.describe('two-factor login', () => {
	test('a two-factor user completes the second login step', async ({ page, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const user = await registerUser(baseURL, {
			name: `E2E Two Factor ${suffix}`,
			email: `e2e-2fa-${suffix}@bizmate.test`,
			password: randomPassword(),
		});

		let secret = '';
		const api = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			storageState: user.state,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		try {
			const setup = await api.post('/api/auth/account/2fa/setup', { data: { password: user.password } });
			expect(setup.ok()).toBeTruthy();
			secret = (await setup.json()).data.secret as string;
			const enable = await api.post('/api/auth/account/2fa/enable', { data: { code: totpCode(secret) } });
			expect(enable.ok()).toBeTruthy();

			// start the browser logged out: revoke the setup session
			const sessions = (await (await api.get('/api/auth/account/sessions')).json()).data as Array<{ id: string }>;
			for (const session of sessions) {
				await api.post('/api/auth/account/sessions/revoke', { data: { sessionId: session.id } });
			}
		} finally {
			await api.dispose();
		}

		await page.goto('/auth/login');
		await page.getByLabel(/^Email/).fill(user.email);
		await page.getByLabel(/^Password/).fill(user.password);
		await page.getByRole('button', { name: 'Login', exact: true }).click();

		await page.getByLabel(/^Two-factor code/).fill(totpCode(secret));
		await page.getByRole('button', { name: 'Verify', exact: true }).click();

		await expect.poll(async () => (await page.context().cookies()).some((cookie) => cookie.name === 'token')).toBe(true);
	});
});
