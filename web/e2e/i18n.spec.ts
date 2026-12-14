import { authFile, expect, test, uniqueSuffix } from './fixtures';
import { format } from 'date-fns';
import { hi } from 'date-fns/locale';

test.use({ storageState: authFile('owner') });

test('@core the language switch survives a reload', async ({ page, fixtures }) => {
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

	// the choice reaches real pages, not only the chooser
	await page.goto('/');
	await expect(page.getByRole('heading', { name: 'अपने संगठन को आत्मविश्वास से प्रबंधित करें' })).toBeVisible();
	await page.goto(`/app/${fixtures.workspace.id}/forms/${fixtures.sampleFormId}/designer`);
	await expect(page.getByRole('button', { name: 'सहेजें और पूर्वावलोकन करें' })).toBeVisible();
});

test('@core Urdu switches the document to right-to-left', async ({ page }) => {
	await page.goto('/app');
	await expect(page.getByRole('heading', { name: 'Choose Workspace' })).toBeVisible();

	await expect(async () => {
		await page.getByRole('combobox').selectOption('ur');
		await expect(page.locator('html')).toHaveAttribute('dir', 'rtl', { timeout: 2_000 });
	}).toPass({ timeout: 30_000 });

	await expect(page.locator('html')).toHaveAttribute('lang', 'ur');
	// the server layout reads the locale cookie: direction survives a reload
	await page.reload();
	await expect(page.locator('html')).toHaveAttribute('dir', 'rtl');
});

test('@core activity action labels are translated', async ({ page, apiAs, fixtures }, testInfo) => {
	const suffix = uniqueSuffix(testInfo);
	const owner = await apiAs('owner');
	const created = await owner.post('/api/auth/workspaces/create', { data: { name: `E2E i18n ${suffix}`, color: '#123456', description: '' } });
	expect(created.ok()).toBeTruthy();
	const workspaceId = (await created.json()).data.id as string;

	try {
		await page.goto('/app');
		await expect(async () => {
			await page.getByRole('combobox').selectOption('hi');
			await expect(page.getByRole('heading', { name: 'वर्कस्पेस चुनें' })).toBeVisible({ timeout: 2_000 });
		}).toPass({ timeout: 30_000 });

		// the workspace-created log is written asynchronously: reload until it lands
		await expect(async () => {
			await page.goto(`/app/${workspaceId}/admin?tab=activity`);
			await expect(page.getByText('वर्कस्पेस बनाया').first()).toBeVisible({ timeout: 5_000 });
		}).toPass({ timeout: 30_000 });
		await expect(page.getByRole('heading', { name: 'वर्कस्पेस गतिविधि' })).toBeVisible();
		// timestamps go through the one shared formatter and follow the language
		const hindiMonth = format(new Date(), 'MMM', { locale: hi });
		await expect(page.getByText(new RegExp(`\\d{2} ${hindiMonth} \\d{4}`)).first()).toBeVisible();
	} finally {
		await owner.post(`/api/auth/${workspaceId}/workspace/delete`, { data: { password: fixtures.password } });
	}
});
