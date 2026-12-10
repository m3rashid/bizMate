import { authFile, expect, test } from './fixtures';

test.use({ storageState: authFile('owner') });

test.describe('workspace dashboard', () => {
	test('@core shows the summary cards and app links', async ({ page, fixtures, apiAs }) => {
		await page.goto(`/app/${fixtures.workspace.id}`);

		await expect(page.getByText('View your active/inactive forms')).toBeVisible();
		await expect(page.getByText('Number of members in the workspace')).toBeVisible();
		await expect(page.getByRole('heading', { name: 'Apps and Services' })).toBeVisible();

		// loop health combines views, responses and triage
		await expect(page.getByText('How responses flow back to you')).toBeVisible();
		await expect(page.getByText('Viewed within 24h')).toBeVisible();
		await expect(page.getByText('Time to first response')).toBeVisible();
		await expect(page.getByText('Acted on')).toBeVisible();

		// the public form page records a view (204, anonymous-friendly)
		const owner = await apiAs('owner');
		const viewed = await owner.post(`/api/${fixtures.workspace.id}/forms/${fixtures.sampleFormId}/viewed`);
		expect(viewed.status()).toBe(204);

		await page.getByRole('link', { name: /Manage all forms/ }).click();
		await expect(page).toHaveURL(/\/forms\?page=1/);
		await expect(page.getByRole('heading', { name: 'Forms', exact: true })).toBeVisible();
	});
});

test.describe('workspace activity', () => {
	test('lists activity and paginates through it', async ({ page, fixtures }) => {
		await page.goto(`/app/${fixtures.workspace.id}/admin?tab=activity`);

		await expect(page.getByRole('heading', { name: 'Workspace Activity', exact: true })).toBeVisible();
		await expect(page.getByRole('columnheader', { name: 'User', exact: true })).toBeVisible();
		await expect(page.getByRole('columnheader', { name: 'Action', exact: true })).toBeVisible();

		const next = page.getByRole('button', { name: 'Next' });
		await expect(async () => {
			await next.click();
			await expect(page).toHaveURL(/page=2/, { timeout: 3_000 });
		}).toPass({ timeout: 30_000 });
		await expect(page.getByText(/Showing\s*16/)).toBeVisible();

		const download = page.waitForEvent('download');
		await page.getByRole('link', { name: 'Export', exact: true }).click();
		expect((await download).suggestedFilename()).toBe('activity.csv');
	});
});
