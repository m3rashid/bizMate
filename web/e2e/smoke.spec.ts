import { expect, test } from '@playwright/test';

test('public pages render', async ({ page }) => {
	await page.goto('/');
	await expect(page.getByRole('heading', { name: 'Manage your organization with confidence' })).toBeVisible();

	await page.goto('/about');
	await expect(page).toHaveTitle(/About/);

	await page.goto('/support');
	await expect(page.getByRole('heading', { name: 'How can we help?' })).toBeVisible();
});

test('backend is reachable through caddy', async ({ request }) => {
	const health = await request.get('/health');
	expect(health.status()).toBe(200);

	const api = await request.get('/api');
	expect(api.status()).toBe(200);
	expect(await api.text()).toBe('Hello, World!');
});
