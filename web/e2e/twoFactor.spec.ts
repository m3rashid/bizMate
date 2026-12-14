import { expect, originOf, test, uniqueSuffix } from './fixtures';
import { randomPassword, registerUser, totpCode, type RegisteredUser } from './accounts';
import { tokenFromMailbox } from './mailbox';
import { request as playwrightRequest, type Page } from '@playwright/test';

// Turns 2FA on through the API and returns the session, TOTP secret and the
// one-time recovery codes.
async function enableTwoFactor(baseURL: string | undefined, user: RegisteredUser) {
	const api = await playwrightRequest.newContext({
		baseURL,
		ignoreHTTPSErrors: true,
		storageState: user.state,
		extraHTTPHeaders: { Origin: originOf(baseURL) },
	});
	const setup = await api.post('/api/auth/account/2fa/setup', { data: { password: user.password } });
	expect(setup.ok()).toBeTruthy();
	const secret = (await setup.json()).data.secret as string;
	const enable = await api.post('/api/auth/account/2fa/enable', { data: { code: totpCode(secret) } });
	expect(enable.ok()).toBeTruthy();
	const codes = (await enable.json()).data.recoveryCodes as string[];
	return { api, secret, codes };
}

async function loginChallenge(baseURL: string | undefined, email: string, password: string) {
	const loginApi = await playwrightRequest.newContext({
		baseURL,
		ignoreHTTPSErrors: true,
		extraHTTPHeaders: { Origin: originOf(baseURL) },
	});
	const login = await loginApi.post('/api/auth/login', { data: { email, password } });
	expect(login.ok()).toBeTruthy();
	const challenge = (await login.json()).data.challenge as string;
	expect(challenge).toBeTruthy();
	return { loginApi, challenge };
}

test.describe('two-factor upgrades', () => {
	test('@core regenerating recovery codes invalidates the old ones', async ({ baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const user = await registerUser(baseURL, {
			name: `E2E Regen ${suffix}`,
			email: `e2e-rg-${suffix}@bizmate.test`,
			password: randomPassword(),
		});
		const { api, codes } = await enableTwoFactor(baseURL, user);
		try {
			const regen = await api.post('/api/auth/account/2fa/recovery-codes', { data: { password: user.password } });
			expect(regen.ok()).toBeTruthy();
			const newCodes = (await regen.json()).data.recoveryCodes as string[];
			expect(newCodes).toHaveLength(8);
			expect(newCodes).not.toEqual(codes);

			const first = await loginChallenge(baseURL, user.email, user.password);
			try {
				const old = await first.loginApi.post('/api/auth/login/2fa', { data: { challenge: first.challenge, code: codes[0] } });
				expect(old.status(), 'a superseded recovery code must be rejected').toBe(401);
			} finally {
				await first.loginApi.dispose();
			}

			const second = await loginChallenge(baseURL, user.email, user.password);
			try {
				const fresh = await second.loginApi.post('/api/auth/login/2fa', { data: { challenge: second.challenge, code: newCodes[0] } });
				expect(fresh.ok()).toBeTruthy();

				const account = await (await api.get('/api/auth/account')).json();
				expect(account.data.recoveryCodesRemaining).toBe(7);
			} finally {
				await second.loginApi.dispose();
			}
		} finally {
			await api.dispose();
		}
	});

	test('@core a trusted device skips the second factor for 30 days', async ({ page, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const user = await registerUser(baseURL, {
			name: `E2E Trusted ${suffix}`,
			email: `e2e-td-${suffix}@bizmate.test`,
			password: randomPassword(),
		});
		const { api, secret } = await enableTwoFactor(baseURL, user);
		try {
			await page.goto('/auth/login');
			await page.getByLabel(/^Email/).fill(user.email);
			await page.getByLabel(/^Password/).fill(user.password);
			await page.getByRole('button', { name: 'Login', exact: true }).click();

			await page.getByLabel(/^Two-factor code/).fill(totpCode(secret));
			await page.getByLabel('Trust this device for 30 days').check();
			await page.getByRole('button', { name: 'Verify', exact: true }).click();
			await expect.poll(async () => (await page.context().cookies()).some((cookie) => cookie.name === 'trusted_device')).toBe(true);

			// a later login from the same browser must go straight through
			await page.request.post('/api/auth/logout', { headers: { Origin: originOf(baseURL) } });
			await page.context().clearCookies({ name: 'token' });
			// Firefox and WebKit abort this goto while the post-login redirect is
			// still in flight; retry once the aborted navigation has settled
			await page.goto('/auth/login').catch(async (error) => {
				if (!/NS_BINDING_ABORTED|interrupted by another navigation/.test(String(error))) throw error;
				await page.goto('/auth/login');
			});
			await page.getByLabel(/^Email/).fill(user.email);
			await page.getByLabel(/^Password/).fill(user.password);
			await page.getByRole('button', { name: 'Login', exact: true }).click();

			await expect(page.getByLabel(/^Two-factor code/)).toHaveCount(0);
			await expect.poll(async () => (await page.context().cookies()).some((cookie) => cookie.name === 'token')).toBe(true);
		} finally {
			await api.dispose();
		}
	});

	test('@core an emailed fallback code completes the login exactly once', async ({ baseURL }, testInfo) => {
		// delivery can wait out an outbox retry backoff: allow two minutes
		test.slow();
		const suffix = uniqueSuffix(testInfo);
		const user = await registerUser(baseURL, {
			name: `E2E Mail OTP ${suffix}`,
			email: `e2e-mo-${suffix}@bizmate.test`,
			password: randomPassword(),
		});
		const { api } = await enableTwoFactor(baseURL, user);
		try {
			const { loginApi, challenge } = await loginChallenge(baseURL, user.email, user.password);
			try {
				const requested = await loginApi.post('/api/auth/login/2fa/email', { data: { challenge } });
				expect(requested.ok()).toBeTruthy();
				const code = await tokenFromMailbox(user.email, /login code is\s*(\d{6})/i, 120_000);

				const login = await loginApi.post('/api/auth/login/2fa', { data: { challenge, code } });
				expect(login.ok()).toBeTruthy();

				// the code is single-use: replaying it on a fresh challenge fails
				const replay = await loginChallenge(baseURL, user.email, user.password);
				try {
					const reused = await replay.loginApi.post('/api/auth/login/2fa', { data: { challenge: replay.challenge, code } });
					expect(reused.status()).toBe(401);
				} finally {
					await replay.loginApi.dispose();
				}
			} finally {
				await loginApi.dispose();
			}
		} finally {
			await api.dispose();
		}
	});

	test('@core the setup step shows a scannable QR code next to the manual secret', async ({ pageAs, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const user = await registerUser(baseURL, {
			name: `E2E QR ${suffix}`,
			email: `e2e-qr-${suffix}@bizmate.test`,
			password: randomPassword(),
		});
		const page = await pageAs(user.state);
		await page.goto('/app/account');

		const card = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Two-factor authentication' }) });
		await card.locator('input[name="password"]').fill(user.password);
		await card.getByRole('button', { name: 'Set up two-factor authentication' }).click();

		await expect(card.locator('svg').first()).toBeVisible();
		await expect(card.locator('code')).not.toBeEmpty();
		await expect(card.getByText('Or enter this secret manually')).toBeVisible();
	});
});

async function addVirtualAuthenticator(page: Page) {
	const client = await page.context().newCDPSession(page);
	await client.send('WebAuthn.enable');
	const { authenticatorId } = await client.send('WebAuthn.addVirtualAuthenticator', {
		options: {
			protocol: 'ctap2',
			transport: 'internal',
			hasResidentKey: true,
			hasUserVerification: true,
			isUserVerified: true,
			automaticPresenceSimulation: true,
		},
	});
	return { client, authenticatorId };
}

test.describe('passkeys', () => {
	// the WebAuthn virtual authenticator is exposed through Chrome DevTools
	test.skip(({ browserName }) => browserName !== 'chromium', 'virtual authenticator is Chromium-only');

	test('@core registers a passkey and signs in with it', async ({ page, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const user = await registerUser(baseURL, {
			name: `E2E Passkey ${suffix}`,
			email: `e2e-pk-${suffix}@bizmate.test`,
			password: randomPassword(),
		});

		await page.goto('/auth/login');
		await page.getByLabel(/^Email/).fill(user.email);
		await page.getByLabel(/^Password/).fill(user.password);
		await page.getByRole('button', { name: 'Login', exact: true }).click();
		await expect.poll(async () => (await page.context().cookies()).some((cookie) => cookie.name === 'token')).toBe(true);

		const { client } = await addVirtualAuthenticator(page);

		await page.goto('/app/account');
		const card = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Passkeys' }) });
		await card.locator('input[name="name"]').fill('E2E virtual passkey');
		await card.locator('input[name="password"]').fill(user.password);
		await card.getByRole('button', { name: 'Add a passkey' }).click();
		await expect(card.getByText('E2E virtual passkey')).toBeVisible();

		// passwordless: a discoverable credential is enough to sign in
		await page.request.post('/api/auth/logout', { headers: { Origin: originOf(baseURL) } });
		await page.context().clearCookies();
		await page.goto('/auth/login');
		await page.getByRole('button', { name: 'Sign in with a passkey' }).click();

		await expect.poll(async () => (await page.context().cookies()).some((cookie) => cookie.name === 'token')).toBe(true);
		await client.detach();
	});
});
