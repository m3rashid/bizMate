import { registerUser } from './accounts';
import { authFile, expect, findUserPage, test, uniqueSuffix, waitForSettled } from './fixtures';
import { tokenFromMailbox } from './mailbox';
import type { Page } from '@playwright/test';

// The Save button of the role form, retried because the just-closed permission modal can swallow the first click during its leave transition.
async function saveRoleUntilList(page: Page) {
	await expect(async () => {
		if (!page.url().includes('tab=roles')) {
			await page
				.locator('form')
				.filter({ has: page.getByLabel(/^Name/) })
				.getByRole('button', { name: 'Save', exact: true })
				.click({ timeout: 5_000 });
		}
		await expect(page).toHaveURL(/\/hr\?tab=roles/, { timeout: 3_000 });
	}).toPass({ timeout: 30_000 });
}

test.describe('hr as a workspace admin', () => {
	test.use({ storageState: authFile('owner') });

	test('@core lists users and opens the detail tabs', async ({ page, fixtures }) => {
		await page.goto(`/app/${fixtures.workspace.id}/hr?tab=users&page=1`);
		await expect(page.getByRole('heading', { name: 'Members', exact: true })).toBeVisible();

		const dialog = page.getByRole('dialog');
		await expect(async () => {
			await page
				.getByRole('button', { name: /^View .* details$/ })
				.first()
				.click();
			await expect(dialog.getByText('Member Details').last()).toBeVisible({ timeout: 3_000 });
		}).toPass({ timeout: 30_000 });
		await waitForSettled(dialog.getByText('Member Details').last());

		await expect(async () => {
			await dialog.getByText('Roles', { exact: true }).last().click();
			await expect(dialog.getByText('Assigned').first()).toBeVisible({ timeout: 2_000 });
		}).toPass({ timeout: 30_000 });

		await expect(async () => {
			await dialog.getByText('Bare Permissions').last().click();
			await expect(dialog.getByText('Assign new permission')).toBeVisible({ timeout: 2_000 });
		}).toPass({ timeout: 30_000 });
	});

	test('@core a Hindi edit keeps a default role name canonical', async ({ page, fixtures, apiAs }) => {
		const owner = await apiAs('owner');
		// switch the app to Hindi without going through the picker
		await page.context().addCookies([{ name: 'bizmate-locale', value: 'hi', domain: 'bizmate.test', path: '/' }]);

		const rolesUrl = `/api/${fixtures.workspace.id}/permissions/roles/all?page=1&limit=100`;
		const roles = await (await owner.get(rolesUrl)).json();
		const member = (roles.data.docs as Array<{ id: string; name: string }>).find((role) => role.name === 'Member');
		expect(member).toBeDefined();

		await page.goto(`/app/${fixtures.workspace.id}/hr/edit-role/${member!.id}`);
		const nameInput = page.locator('input[name="name"]');
		await expect(nameInput).toHaveValue('Member');

		// save untouched: the localized label must never become the stored name
		await page.locator('form').filter({ has: nameInput }).locator('button[type="submit"]').click();
		await page.waitForURL(/\/hr\?tab=roles/);

		const after = await (await owner.get(rolesUrl)).json();
		const memberRoles = (after.data.docs as Array<{ name: string }>).filter((role) => role.name === 'Member');
		expect(memberRoles).toHaveLength(1);
	});

	test('@core creates a role with a permission through the UI', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const roleName = `E2E Role ${suffix}`;
		const owner = await apiAs('owner');
		let roleId: string | undefined;

		try {
			await page.goto(`/app/${fixtures.workspace.id}/hr?tab=roles&page=1`);
			await expect(page.getByRole('heading', { name: 'Roles', exact: true })).toBeVisible();
			// the header button can swallow its first click while the list page hydrates; retry until the add-role page is shown
			await expect(async () => {
				if (!page.url().includes('/hr/add-role')) {
					await page.getByRole('button', { name: 'New role' }).click({ timeout: 5_000 });
				}
				await expect(page.getByRole('heading', { name: 'Add Role' })).toBeVisible({ timeout: 3_000 });
			}).toPass({ timeout: 30_000 });

			await page.getByLabel('Name').fill(roleName);
			await page.getByLabel('Description').fill('created by the HR spec');
			await page.getByRole('button', { name: 'Add Permissions' }).click();

			const dialog = page.getByRole('dialog');
			await expect(dialog.getByRole('heading', { name: 'Add Permission' })).toBeVisible();
			await waitForSettled(dialog.getByRole('heading', { name: 'Add Permission' }));
			const selects = dialog.locator('button[aria-haspopup="listbox"]:visible');
			await selects.nth(0).click();
			await page.getByRole('option', { name: 'form', exact: true }).click();
			await selects.nth(1).click();
			await page.getByRole('option', { name: 'read', exact: true }).click();
			await dialog.getByRole('button', { name: 'Save', exact: true }).click();

			await expect(page.getByRole('cell', { name: 'form', exact: true })).toBeVisible();
			await expect(page.getByRole('cell', { name: 'read', exact: true })).toBeVisible();
			await expect(dialog).toBeHidden();
			await saveRoleUntilList(page);

			// the role really exists: the UI can open its edit page
			const rolesResponse = await owner.get(`/api/${fixtures.workspace.id}/permissions/roles/all?page=1&limit=50`);
			expect(rolesResponse.status()).toBe(200);
			const roles = (await rolesResponse.json()).data.docs as Array<{ id: string; name: string }>;
			const created = roles.find((role) => role.name === roleName);
			expect(created, 'created role is missing from the roles list').toBeTruthy();
			roleId = created!.id;

			// The roles list can still be navigating (it syncs ?page=1 into the URL) when this goto starts, which interrupts it; retry until the edit page sticks.
			await expect(async () => {
				await page.goto(`/app/${fixtures.workspace.id}/hr/edit-role/${roleId}`);
				await expect(page.getByRole('heading', { name: `Edit Role (${roleName})` })).toBeVisible({ timeout: 3_000 });
			}).toPass({ timeout: 30_000 });
		} finally {
			if (roleId) await owner.post(`/api/${fixtures.workspace.id}/permissions/roles/delete`, { data: { roleId } });
		}
	});

	test('edits a role and its permissions through the UI', async ({ page, fixtures, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const roleName = `E2E Edit Role ${suffix}`;
		const owner = await apiAs('owner');

		const created = await owner.post(`/api/${fixtures.workspace.id}/permissions/roles/create`, {
			data: {
				name: roleName,
				description: 'before the edit',
				workspaceId: fixtures.workspace.id,
				permissions: [{ object_type: 'form', level: 2 }],
			},
		});
		expect(created.status()).toBe(200);

		const rolesResponse = await owner.get(`/api/${fixtures.workspace.id}/permissions/roles/all?page=1&limit=50`);
		const roleId = ((await rolesResponse.json()).data.docs as Array<{ id: string; name: string }>).find((role) => role.name === roleName)!.id;

		try {
			await page.goto(`/app/${fixtures.workspace.id}/hr/edit-role/${roleId}`);
			await expect(page.getByRole('heading', { name: `Edit Role (${roleName})` })).toBeVisible();

			await page.getByRole('button', { name: 'Add Permissions' }).click();
			const dialog = page.getByRole('dialog');
			await expect(dialog.getByRole('heading', { name: 'Add Permission' })).toBeVisible();
			await waitForSettled(dialog.getByRole('heading', { name: 'Add Permission' }));
			const selects = dialog.locator('button[aria-haspopup="listbox"]:visible');
			await selects.nth(0).click();
			await page.getByRole('option', { name: 'calendar event', exact: true }).click();
			await selects.nth(1).click();
			await page.getByRole('option', { name: 'read', exact: true }).click();
			await dialog.getByRole('button', { name: 'Save', exact: true }).click();
			await expect(dialog).toBeHidden();

			// fill after the dialog proves hydration: a fill before it is reset by the hydrating form
			const description = page.getByLabel('Description');
			await description.fill('updated by the HR spec');
			await expect(description).toHaveValue('updated by the HR spec');

			await page
				.locator('form')
				.filter({ has: page.getByLabel(/^Name/) })
				.getByRole('button', { name: 'Save', exact: true })
				.click();
			await expect(page).toHaveURL(/\/hr\?tab=roles/, { timeout: 20_000 });

			const check = await owner.get(`/api/${fixtures.workspace.id}/permissions/roles/one/${roleId}`);
			const role = (await check.json()).data as { description: string; permissions: unknown[] };
			expect(role.description).toBe('updated by the HR spec');
			expect(role.permissions).toHaveLength(2);
		} finally {
			await owner.post(`/api/${fixtures.workspace.id}/permissions/roles/delete`, { data: { roleId } });
		}
	});

	test('adds and revokes a bare permission for a new member', async ({ page, fixtures, apiAs, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const email = `e2e-perm-${suffix}@bizmate.test`;
		const newUser = await registerUser(baseURL, { name: `E2E Perm ${suffix}`, email, password: fixtures.password });
		const owner = await apiAs('owner');

		// join the workspace through the real invite flow (mailbox token), so the user appears in HR and the permission mutation is isolated to this test
		const sent = await owner.post(`/api/auth/${fixtures.workspace.id}/invites/send`, { data: { email } });
		expect(sent.status()).toBe(200);
		const token = await tokenFromMailbox(email, /inviteToken=([^"&\s]+)/);
		const userApi = await apiAs(newUser.state);
		const invites = (await (await userApi.get('/api/auth/invites/all')).json()).data as Array<{ invite_id: string; email: string }>;
		const invite = invites.find((entry) => entry.email === email)!;
		const accepted = await userApi.post('/api/auth/invites/respond', { data: { inviteId: invite.invite_id, accepted: true, token } });
		expect(accepted.status()).toBe(200);

		await page.goto(`/app/${fixtures.workspace.id}/hr?tab=users&page=1`);
		const dialog = page.getByRole('dialog');
		let userPage = 1;
		await expect(async () => {
			userPage = await findUserPage(owner, fixtures.workspace.id, email);
		}).toPass({ timeout: 30_000 });
		// webkit can interrupt a goto while the SPA is still settling its own navigation; a retried goto is the fix
		await expect(async () => {
			await page.goto(`/app/${fixtures.workspace.id}/hr?tab=users&page=${userPage}`);
		}).toPass();
		// retry only the opening click: once the dialog is open the row is covered by its overlay, so a blind re-click can never succeed
		await expect(async () => {
			if (!(await dialog.isVisible())) {
				await page.getByRole('button', { name: newUser.name, exact: true }).click({ timeout: 3_000 });
			}
			await expect(dialog.getByText('Member Details').last()).toBeVisible({ timeout: 5_000 });
		}).toPass({ timeout: 60_000 });
		await waitForSettled(dialog.getByText('Member Details').last());
		await dialog.getByText('Bare Permissions').last().click();
		await expect(dialog.getByText('Assign new permission')).toBeVisible();

		const selects = dialog.locator('button[aria-haspopup="listbox"]:visible');
		await selects.nth(0).click();
		await page.getByRole('option', { name: 'form', exact: true }).click();
		await selects.nth(1).click();
		await page.getByRole('option', { name: 'read', exact: true }).click();
		await dialog.getByRole('button', { name: 'Save', exact: true }).click();
		await expect(page.getByText('Permission added successfully')).toBeVisible();

		const row = dialog.getByRole('row').filter({ hasText: 'form' }).filter({ hasText: 'read' });
		await expect(row).toHaveCount(1);
		await row.getByRole('button', { name: 'Revoke' }).click();
		await expect(page.getByText('Permission removed successfully')).toBeVisible();
		await expect(row).toHaveCount(0);
	});
});

test.describe('hr as a read-only member', () => {
	test.use({ storageState: authFile('member') });

	test('cannot open the add-role page', async ({ page, fixtures }) => {
		await page.goto(`/app/${fixtures.workspace.id}/hr/add-role`);
		await expect(page.getByRole('heading', { name: 'Unauthorized' })).toBeVisible();
	});
});
