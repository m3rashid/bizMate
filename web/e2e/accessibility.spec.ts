import { authFile, expect, test } from './fixtures';
import AxeBuilder from '@axe-core/playwright';
import type { Page } from '@playwright/test';

// Serious and critical axe findings fail the suite: these are the ones that
// make a primary action unreachable or unreadable (missing names, broken
// contrast, keyboard traps), not stylistic best-practice warnings.
// View transitions and the route progress bar fade content in; axe would
// measure the contrast of a half-transparent page and report false failures.
async function waitForPageToSettle(page: Page) {
	await page.waitForFunction(() => !document.documentElement.classList.contains('nprogress-busy'));
	await page.evaluate(() => Promise.all(document.getAnimations().map((animation) => animation.finished.catch(() => {}))));
}

async function expectNoSeriousViolations(page: Page, path: string) {
	const results = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa']).analyze();
	const blocking = results.violations.filter((violation) => violation.impact === 'serious' || violation.impact === 'critical');
	expect(
		blocking.map(
			(violation) =>
				`${violation.id}: ${violation.help} (${violation.nodes.length} node(s))\n` +
				violation.nodes.map((node) => `  ${node.target.join(' ')} :: ${node.failureSummary}`).join('\n')
		),
		`accessibility violations on ${path}`
	).toEqual([]);
}

test.describe('accessibility of public pages', () => {
	for (const path of ['/auth/login', '/auth/register', '/auth/forgot-password']) {
		test(`${path} has no serious axe violations`, async ({ page }) => {
			await page.goto(path);
			await expect(page.locator('main, form').first()).toBeVisible();
			await waitForPageToSettle(page);
			await expectNoSeriousViolations(page, path);
		});
	}
});

test.describe('accessibility of app pages', () => {
	test.use({ storageState: authFile('owner') });

	test('workspace pages have no serious axe violations', async ({ page, fixtures }) => {
		const workspaceId = fixtures.workspace.id;
		const paths = [
			`/app/${workspaceId}`,
			`/app/${workspaceId}/forms?page=1`,
			`/app/${workspaceId}/calendar`,
			`/app/${workspaceId}/hr?tab=users&page=1`,
			`/app/${workspaceId}/admin?tab=activity`,
			`/app/${workspaceId}/admin?tab=workspace`,
			'/app/account',
		];

		for (const path of paths) {
			await page.goto(path);
			await expect(page.locator('main').first()).toBeVisible();
			await waitForPageToSettle(page);
			await expectNoSeriousViolations(page, path);
		}
	});
});
