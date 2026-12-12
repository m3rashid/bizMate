import { randomPassword, registerUser, totpCode } from './accounts';
import { expect, originOf, runSql, test, uniqueSuffix } from './fixtures';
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
		await page.getByRole('button', { name: fixtures.users.owner.email }).click();
		await page.getByRole('button', { name: 'Logout' }).click();

		await expect.poll(async () => (await page.context().cookies()).some((cookie) => cookie.name === 'token')).toBe(false);

		// logout ends with a full navigation; let it land before visiting /app again
		await page.waitForURL(/\/auth\/login/);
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

// Requests a reset email through the public API and reads its token from the
// delivered mail, so every reset test starts from a real link.
async function resetTokenFor(baseURL: string | undefined, email: string): Promise<string> {
	const api = await playwrightRequest.newContext({
		baseURL,
		ignoreHTTPSErrors: true,
		extraHTTPHeaders: { Origin: originOf(baseURL) },
	});
	try {
		await api.post('/api/auth/forgot-password', { data: { email } });
	} finally {
		await api.dispose();
	}
	return tokenFromMailbox(email, /reset-password\?token=([^"&\s]+)/);
}

test.describe('password reset security', () => {
	test('@core a reset link works only once', async ({ fixtures, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const email = `e2e-ro-${suffix}@bizmate.test`;
		await registerUser(baseURL, { name: `E2E Reset Once ${suffix}`, email, password: fixtures.password });
		const token = await resetTokenFor(baseURL, email);

		const api = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		try {
			expect((await api.post('/api/auth/reset-password', { data: { token, password: `First-${suffix}` } })).ok()).toBeTruthy();
			// the link is bound to the password it was minted for: replaying it fails
			expect((await api.post('/api/auth/reset-password', { data: { token, password: `Second-${suffix}` } })).status()).toBe(400);
		} finally {
			await api.dispose();
		}
	});

	test('@core a reset works while a session is open and revokes it', async ({ fixtures, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const email = `e2e-rs-${suffix}@bizmate.test`;
		const user = await registerUser(baseURL, { name: `E2E Reset Session ${suffix}`, email, password: fixtures.password });
		const token = await resetTokenFor(baseURL, email);

		const api = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		const oldSession = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			storageState: user.state,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		try {
			// an open session does not block the reset
			expect((await api.post('/api/auth/reset-password', { data: { token, password: `Reset-${suffix}` } })).ok()).toBeTruthy();
			// and the reset kills the session opened before it
			expect((await oldSession.get('/api/auth/account')).status()).toBe(401);
		} finally {
			await oldSession.dispose();
			await api.dispose();
		}
	});

	test('@core changing the email invalidates the old reset link', async ({ fixtures, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const email = `e2e-ec-${suffix}@bizmate.test`;
		const newEmail = `e2e-ec2-${suffix}@bizmate.test`;
		const user = await registerUser(baseURL, { name: `E2E Email Change ${suffix}`, email, password: fixtures.password });
		const token = await resetTokenFor(baseURL, email);

		const session = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			storageState: user.state,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		try {
			const changed = await session.post('/api/auth/account/email', { data: { email: newEmail, password: user.password } });
			expect(changed.ok()).toBeTruthy();
		} finally {
			await session.dispose();
		}

		const api = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		try {
			expect((await api.post('/api/auth/reset-password', { data: { token, password: `Changed-${suffix}` } })).status()).toBe(400);
		} finally {
			await api.dispose();
		}
	});
});

test.describe('two-factor security', () => {
	test('@core a pending two-factor challenge dies after a password change', async ({ baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const email = `e2e-2s-${suffix}@bizmate.test`;
		const user = await registerUser(baseURL, { name: `E2E 2FA Stale ${suffix}`, email, password: randomPassword() });

		const session = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			storageState: user.state,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		const loginApi = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		try {
			const setup = await session.post('/api/auth/account/2fa/setup', { data: { password: user.password } });
			expect(setup.ok()).toBeTruthy();
			const secret = (await setup.json()).data.secret as string;
			expect((await session.post('/api/auth/account/2fa/enable', { data: { code: totpCode(secret) } })).ok()).toBeTruthy();

			const login = await loginApi.post('/api/auth/login', { data: { email, password: user.password } });
			const challenge = (await login.json()).data.challenge as string;
			expect(challenge).toBeTruthy();

			const newPassword = randomPassword();
			expect((await session.post('/api/auth/account/password', { data: { currentPassword: user.password, newPassword } })).ok()).toBeTruthy();

			// the challenge was minted for the old token version: it must not complete
			const stale = await loginApi.post('/api/auth/login/2fa', { data: { challenge, code: totpCode(secret) } });
			expect(stale.status()).toBe(401);
		} finally {
			await loginApi.dispose();
			await session.dispose();
		}
	});

	test('@core enables two-factor authentication from the account page', async ({ pageAs, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const user = await registerUser(baseURL, {
			name: `E2E 2FA UI ${suffix}`,
			email: `e2e-2u-${suffix}@bizmate.test`,
			password: randomPassword(),
		});
		const page = await pageAs(user.state);
		await page.goto('/app/account');

		const card = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Two-factor authentication' }) });
		await card.locator('input[name="password"]').fill(user.password);
		await card.getByRole('button', { name: 'Set up two-factor authentication' }).click();

		const secret = (await card.locator('code').textContent())?.trim();
		expect(secret).toBeTruthy();
		await card.getByLabel('Six digit code').fill(totpCode(secret!));
		await card.getByRole('button', { name: 'Enable two-factor authentication' }).click();

		await expect(card.getByText('Enabled')).toBeVisible();
		await expect(page.getByText('Save these recovery codes')).toBeVisible();
	});
});

test.describe('verify email link', () => {
	test('an invalid verify-email token shows the error state', async ({ page }) => {
		await page.goto('/auth/verify-email?token=not-a-real-token');
		await expect(page.getByText('This verification link is invalid or has expired.')).toBeVisible();
	});
});

// Drives the OAuth flow through the mock OIDC provider of the e2e stack. The
// username is the subject and the claims JSON becomes the id_token/userinfo
// claims, so each test gets its own account.
async function oauthLogin(page: Page, email: string) {
	for (let attempt = 0; attempt < 3; attempt++) {
		// a stale OAuth session cookie from a failed attempt poisons the next
		// one, so every attempt starts from a clean jar
		await page.context().clearCookies();
		// the app redirects to the mock provider's login page; submit that form
		// through the request context (the browser double-submits it, and the
		// second callback would consume an already used code) and then follow
		// the provider's redirect to the app callback exactly once
		await page.goto('/api/auth/openid-connect');
		const authorizeUrl = page.url();
		const submitted = await page.request.post(authorizeUrl, {
			form: { username: email, claims: JSON.stringify({ email, name: 'E2E OAuth' }) },
			maxRedirects: 0,
		});
		const location = submitted.headers()['location'];
		expect(location, 'the mock provider must redirect back with a code').toBeTruthy();

		// Firefox withholds the SameSite=Lax OAuth session cookie when the
		// callback navigation starts from the provider's origin; a same-site
		// page first makes the callback a same-site navigation.
		await page.goto('/auth/login');
		await page.goto(location);
		// a completed login bounces from /auth/login to /app; a 2FA login stays
		await page.waitForURL((url) => url.pathname.startsWith('/app') || url.pathname.startsWith('/auth/login'));
		if (!page.url().includes('error=auth_failed')) return;
	}
	throw new Error('OAuth login kept failing');
}

// Turns 2FA on from the account page and returns the TOTP secret. OAuth
// accounts have no password, so the setup form only asks for the code.
async function enableTwoFactorFromAccount(page: Page): Promise<string> {
	await page.goto('/app/account');
	const card = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Two-factor authentication' }) });
	await card.getByRole('button', { name: 'Set up two-factor authentication' }).click();
	const secret = (await card.locator('code').textContent())!.trim();
	await card.getByLabel('Six digit code').fill(totpCode(secret));
	await card.getByRole('button', { name: 'Enable two-factor authentication' }).click();
	await expect(card.getByText('Enabled')).toBeVisible();
	return secret;
}

test.describe('oauth security', () => {
	// The mock OIDC provider's shared login state is not stable with several
	// OAuth flows at once, and the redirect chain differs per engine. The
	// product logic under test is browser-independent.
	test.describe.configure({ mode: 'serial' });
	test.skip(({ browserName }) => browserName !== 'chromium', 'mock OIDC provider is only stable for one serial flow');

	test('@core an OAuth login with 2FA enabled asks for the second factor', async ({ page }, testInfo) => {
		const email = `e2e-oa-${uniqueSuffix(testInfo)}@bizmate.test`;
		await oauthLogin(page, email);
		await expect(page).toHaveURL(/\/app/);
		const secret = await enableTwoFactorFromAccount(page);

		// a fresh OAuth round: the provider proves the identity, the second
		// factor must still be asked for
		await page.context().clearCookies();
		await oauthLogin(page, email);
		await expect(page).toHaveURL(/twoFactorRequired=true/);
		await page.getByLabel('Two-factor code').fill(totpCode(secret));
		await page.getByRole('button', { name: 'Verify', exact: true }).click();
		await expect.poll(async () => (await page.context().cookies()).some((cookie) => cookie.name === 'token')).toBe(true);
	});

	test('@core an OAuth account must prove its second factor to disable 2FA', async ({ page }, testInfo) => {
		const email = `e2e-ob-${uniqueSuffix(testInfo)}@bizmate.test`;
		await oauthLogin(page, email);
		await expect(page).toHaveURL(/\/app/);
		const secret = await enableTwoFactorFromAccount(page);

		await page.goto('/app/account');
		const card = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Two-factor authentication' }) });
		await card.getByLabel('Two-factor or recovery code').fill('000000');
		await card.getByRole('button', { name: 'Disable two-factor authentication' }).click();
		// the wrong code changed nothing
		await expect(card.getByText('Enabled')).toBeVisible();

		await card.getByLabel('Two-factor or recovery code').fill(totpCode(secret));
		await card.getByRole('button', { name: 'Disable two-factor authentication' }).click();
		await expect(card.getByText('Enabled')).toHaveCount(0);
	});
});

test.describe('device list expiry', () => {
	test('@core keeps live sessions and hides stale ones', async ({ baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const user = await registerUser(baseURL, {
			name: `E2E Devices ${suffix}`,
			email: `e2e-dv-${suffix}@bizmate.test`,
			password: randomPassword(),
		});
		// the observing session stays active; the second one is aged by SQL
		const current = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			storageState: user.state,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		const other = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			userAgent: 'e2e-stale-device',
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		try {
			expect((await other.post('/api/auth/login', { data: { email: user.email, password: user.password } })).ok()).toBeTruthy();

			const sessions = async () =>
				(await (await current.get('/api/auth/account/sessions')).json()).data as Array<{ id: string; userAgent: string }>;
			const stale = (await sessions()).find((session) => session.userAgent === 'e2e-stale-device');
			expect(stale).toBeTruthy();

			// an old creation date alone must not hide a session that is still active
			runSql(`update user_sessions set created_at = now() - interval '3 days' where id = '${stale!.id}'`);
			expect((await sessions()).some((session) => session.id === stale!.id)).toBe(true);

			// no activity for over a day: it drops off the active device list
			runSql(`update user_sessions set last_seen_at = now() - interval '25 hours' where id = '${stale!.id}'`);
			expect((await sessions()).some((session) => session.id === stale!.id)).toBe(false);
		} finally {
			await other.dispose();
			await current.dispose();
		}
	});
});

test.describe('login lockout', () => {
	test('@core a locked account recovers through a password reset', async ({ fixtures, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const email = `e2e-lk-${suffix}@bizmate.test`;
		await registerUser(baseURL, { name: `E2E Lockout ${suffix}`, email, password: fixtures.password });

		const api = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			extraHTTPHeaders: { Origin: originOf(baseURL) },
		});
		try {
			for (let attempt = 0; attempt < 5; attempt++) {
				expect((await api.post('/api/auth/login', { data: { email, password: `wrong-password-${attempt}` } })).status()).toBe(401);
			}
			// even the right password is refused while the account is locked
			expect((await api.post('/api/auth/login', { data: { email, password: fixtures.password } })).status()).toBe(429);

			const token = await resetTokenFor(baseURL, email);
			const newPassword = `Recovered-${suffix}`;
			expect((await api.post('/api/auth/reset-password', { data: { token, password: newPassword } })).ok()).toBeTruthy();
			expect((await api.post('/api/auth/login', { data: { email, password: newPassword } })).ok()).toBeTruthy();
		} finally {
			await api.dispose();
		}
	});
});
