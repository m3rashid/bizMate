import { authFile, expect, loadFixtures, test, uniqueSuffix, type FixturesData } from './fixtures';
import { buildMatrix, fillTemplate, resolveTemplateValue, type UiCase } from './matrix';
import type { Page } from '@playwright/test';

const fixtures = loadFixtures();
const matrix = buildMatrix(fixtures);
const roles = [...new Set(matrix.map((row) => row.role))];

// One Playwright test per row: each test asserts the UI a role sees AND the
// API behind the same action, so the two can never silently drift apart.
for (const role of roles) {
	test.describe(`role: ${role}`, () => {
		test.use({ storageState: authFile(role) });

		for (const row of matrix.filter((entry) => entry.role === role)) {
			test(row.name, async ({ page, apiAs }, testInfo) => {
				const suffix = uniqueSuffix(testInfo);

				if (row.ui) {
					await assertUi(page, row.ui, fixtures, role, suffix);
				}

				if (row.api) {
					const api = await apiAs(role);
					const path = fillTemplate(row.api.path, fixtures, role, suffix);
					const data = resolveTemplateValue(row.api.data, fixtures, role, suffix);
					const response = row.api.method === 'GET' ? await api.get(path) : await api.post(path, { data });

					expect(response.status(), `${row.api.method} ${path}`).toBe(row.api.expectStatus);
				}
			});
		}
	});
}

async function assertUi(page: Page, ui: UiCase, fixtures: FixturesData, role: string, suffix: string) {
	const path = fillTemplate(ui.path, fixtures, role, suffix);
	await page.goto(path);

	if (ui.dismissDialog) {
		// the calendar opens a beta notice modal that aria-hides the page
		await page.getByRole('dialog').locator('svg').first().click();
		await expect(page.getByRole('dialog')).toBeHidden();
	}

	const heading = (name: string) => page.getByRole('heading', { name, exact: true });

	if (ui.expect === 'workspace-not-found') {
		await expect(heading('Workspace not found')).toBeVisible();
		return;
	}

	if (ui.expect === 'unauthorized') {
		await expect(heading('Unauthorized')).toBeVisible();
	} else {
		await expect(page.locator('main').first()).toBeVisible();
		if (ui.heading) await expect(heading(ui.heading)).toBeVisible();
		await expect(heading('Workspace not found')).toHaveCount(0);
	}

	if (ui.control) {
		const control = page.getByRole(ui.control.kind, { name: ui.control.name, exact: true });
		if (ui.control.visible) await expect(control).toBeVisible();
		else await expect(control).toBeHidden();
	}
}
