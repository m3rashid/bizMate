import { expect, test } from './fixtures';

test.describe('public pages', () => {
	test('the home page renders its hero and footer navigation', async ({ page }) => {
		await page.goto('/');
		await expect(page.getByRole('heading', { name: 'Manage your organization with confidence' })).toBeVisible();

		await page.getByRole('navigation', { name: 'Footer' }).getByRole('link', { name: 'Support' }).click();
		await expect(page.getByRole('heading', { name: 'How can we help?' })).toBeVisible();
	});

	test('about, changelogs and support render', async ({ page }) => {
		await page.goto('/about');
		await expect(page).toHaveTitle(/About - Bizmate/);
		await expect(page.getByRole('heading', { name: "We're changing the way people manage business" })).toBeVisible();

		await page.goto('/changelogs');
		await expect(page.getByRole('heading', { name: 'Changelogs' })).toBeVisible();

		await page.goto('/support');
		await expect(page.getByRole('heading', { name: 'How can we help?' })).toBeVisible();
	});
});

test.describe('not-found and unauthorized states', () => {
	test('an unknown public path renders the 404 page', async ({ page }) => {
		await page.goto('/this-page-does-not-exist');
		await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible();
		await expect(page.getByRole('link', { name: 'Go back home' })).toBeVisible();
	});

	test('a malformed form id inside a workspace renders the 404 page', async ({ page, fixtures }) => {
		// form fill-up URLs are public, so no session is needed to hit this route
		await page.goto(`/app/${fixtures.workspace.id}/forms/not-a-form`);
		await expect(page.getByRole('heading', { name: 'Page not found' })).toBeVisible();
	});
});
