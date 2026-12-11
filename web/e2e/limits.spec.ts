import { registerUser } from './accounts';
import { expect, originOf, test, uniqueSuffix } from './fixtures';
import { mailCountTo } from './mailbox';
import { request as playwrightRequest } from '@playwright/test';

test('@core forgot-password sends one email per cooldown and answers the same', async ({ fixtures, baseURL }, testInfo) => {
	const suffix = uniqueSuffix(testInfo);
	const email = `e2e-rc-${suffix}@bizmate.test`;
	await registerUser(baseURL, { name: `E2E Reset Cooldown ${suffix}`, email, password: fixtures.password });

	const api = await playwrightRequest.newContext({
		baseURL,
		ignoreHTTPSErrors: true,
		extraHTTPHeaders: { Origin: originOf(baseURL) },
	});
	try {
		const first = await api.post('/api/auth/forgot-password', { data: { email } });
		const second = await api.post('/api/auth/forgot-password', { data: { email } });
		expect(first.status()).toBe(200);
		expect(second.status()).toBe(200);
		// identical answer: the throttle must not reveal whether the account exists
		expect(await second.json()).toEqual(await first.json());

		const resetPattern = /reset-password\?token=/;
		await expect.poll(async () => mailCountTo(email, resetPattern), { timeout: 30_000 }).toBe(1);
		// the second request was inside the cooldown: no second mail arrives
		await new Promise((resolve) => setTimeout(resolve, 3_000));
		expect(await mailCountTo(email, resetPattern)).toBe(1);
	} finally {
		await api.dispose();
	}
});

test('@core parallel exports are capped per user and workspace', async ({ fixtures, apiAs }) => {
	const owner = await apiAs('owner');
	// the users table is big enough that generating the workbook takes long
	// enough to overlap the parallel requests
	const body = {
		tableName: 'user_table',
		fields: ['id', 'name', 'email', 'created_at'],
		format: 'xlsx',
	};

	// the caps are concurrency limits, so the request has to overlap itself:
	// retried until at least one of the parallel exports is refused
	await expect(async () => {
		const statuses = await Promise.all(
			Array.from({ length: 4 }, async () => (await owner.post(`/api/${fixtures.workspace.id}/export/table`, { data: body })).status())
		);
		expect(statuses.filter((status) => status === 429).length).toBeGreaterThan(0);
		expect(statuses.filter((status) => status === 200).length).toBeGreaterThan(0);
	}).toPass({ timeout: 60_000 });
});
