import { authFile, expect, test } from './fixtures';

test.use({ storageState: authFile('owner') });

test('@core the language switch survives a reload', async ({ page }) => {
	await page.goto('/app');
	await expect(page.getByRole('heading', { name: 'Choose Workspace' })).toBeVisible();

	// retried: the first change can fire before React hydrates the select
	await expect(async () => {
		await page.getByRole('combobox').selectOption('hi');
		await expect(page.getByRole('heading', { name: 'वर्कस्पेस चुनें' })).toBeVisible({ timeout: 2_000 });
	}).toPass({ timeout: 30_000 });

	// the cookie is the only storage: a reload must keep Hindi
	await page.reload();
	await expect(page.getByRole('heading', { name: 'वर्कस्पेस चुनें' })).toBeVisible();
	await expect(page.locator('html')).toHaveAttribute('lang', 'hi');
	await expect(page.getByRole('combobox')).toHaveValue('hi');
});
