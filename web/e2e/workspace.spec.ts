import { registerUser } from './accounts';
import { authFile, expect, test, uniqueSuffix } from './fixtures';
import { createForm } from './formFactory';
import { tokenFromMailbox } from './mailbox';

test.describe('workspace chooser', () => {
	test.use({ storageState: authFile('owner') });

	test('@core lists the workspaces and switches into one', async ({ page, fixtures }) => {
		await page.goto('/app');
		await expect(page.getByRole('heading', { name: 'Choose Workspace' })).toBeVisible();
		await expect(page.getByText('No pending invitations')).toBeVisible();

		// retried: a click can be lost while the freshly loaded page hydrates
		await expect(async () => {
			await page.getByRole('button', { name: fixtures.workspace.name }).click();
			await expect(page).toHaveURL(new RegExp(`/app/${fixtures.workspace.id}$`), { timeout: 3_000 });
		}).toPass({ timeout: 30_000 });
		await expect(page.getByRole('heading', { name: 'Members', exact: true })).toBeVisible();
	});

	test('creates a workspace and opens it', async ({ page, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E Workspace ${suffix}`;
		const owner = await apiAs('owner');

		await page.goto('/app');
		const dialog = page.getByRole('dialog');
		await page.getByRole('button', { name: 'New workspace' }).click();
		await expect(dialog.getByRole('heading', { name: 'New workspace' })).toBeVisible();

		await dialog.getByLabel('Name').fill(name);
		await dialog.getByLabel('Description').fill('created by the workspace spec');

		// poll the API instead of the modal: its leave transition makes the
		// dialog's own visibility unreliable right after the click. The click is
		// only repeated while the row is missing, so a successful submit is
		// never duplicated and a lost click is retried.
		const workspaceList = async () => (await (await owner.get('/api/auth/workspaces')).json()).data as Array<{ id: string; name: string }>;
		let createdId: string | undefined;
		await expect(async () => {
			const existing = (await workspaceList()).find((workspace) => workspace.name === name);
			if (!existing) await dialog.getByRole('button', { name: 'Create workspace' }).click();
			await expect
				.poll(async () => ((createdId = (await workspaceList()).find((workspace) => workspace.name === name)?.id), createdId), { timeout: 3_000 })
				.toBeTruthy();
		}).toPass({ timeout: 60_000 });

		await page.goto('/app');
		const card = page.getByRole('button', { name });
		await expect(card).toBeVisible();
		// retried: a click can be lost while the freshly loaded page hydrates
		await expect(async () => {
			await card.click();
			await expect(page).toHaveURL(new RegExp(`/app/${createdId}$`), { timeout: 3_000 });
		}).toPass({ timeout: 30_000 });
		await expect(page.getByRole('heading', { name: 'Members', exact: true })).toBeVisible();
	});
});

test.describe('workspace settings', () => {
	test.use({ storageState: authFile('owner') });

	test('renames a workspace', async ({ page, apiAs }, testInfo) => {
		const owner = await apiAs('owner');
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E Rename ${suffix}`;
		const created = await owner.post('/api/auth/workspaces/create', { data: { name, color: '#123456', description: 'rename me' } });
		expect(created.ok()).toBeTruthy();
		const workspaceId = (await created.json()).data.id as string;

		await page.goto(`/app/${workspaceId}/admin?tab=workspace`);
		await expect(page.getByRole('heading', { name: 'Workspace settings' })).toBeVisible();

		const renamed = `${name} renamed`;
		await page.getByRole('textbox', { name: /^Name/ }).fill(renamed);
		await page.getByRole('button', { name: 'Save changes' }).click();

		await expect
			.poll(
				async () => {
					const list = (await (await owner.get('/api/auth/workspaces')).json()).data as Array<{ id: string; name: string }>;
					return list.find((workspace) => workspace.id === workspaceId)?.name;
				},
				{ timeout: 15_000 }
			)
			.toBe(renamed);
	});
});

test.describe('workspace settings cards', () => {
	test.use({ storageState: authFile('owner') });

	test('@core deleting a workspace requires its password', async ({ page, apiAs, fixtures }, testInfo) => {
		const owner = await apiAs('owner');
		const name = `E2E Delete ${uniqueSuffix(testInfo)}`;
		const created = await owner.post('/api/auth/workspaces/create', { data: { name, color: '#123456', description: 'delete me' } });
		expect(created.ok()).toBeTruthy();
		const workspaceId = (await created.json()).data.id as string;

		await page.goto(`/app/${workspaceId}/admin?tab=workspace`);
		const deleteCard = page.locator('section').filter({ has: page.getByRole('heading', { name: 'Delete workspace' }) });
		await expect(deleteCard).toBeVisible();
		await expect(page.locator('section').filter({ has: page.getByRole('heading', { name: 'Transfer ownership' }) })).toBeVisible();
		// the workspace has a single member, so there is nobody to transfer it to
		await expect(page.getByRole('button', { name: /^New owner/ })).toBeDisabled();

		const trigger = deleteCard.getByRole('button', { name: 'Delete workspace', exact: true });
		await expect(trigger).toBeDisabled();

		await deleteCard.locator('#deleteWorkspacePassword').fill('not-the-password');
		await trigger.click();
		await page.getByRole('dialog').getByRole('button', { name: 'Delete', exact: true }).click();
		await expect(page.getByText('Password is incorrect').first()).toBeVisible();

		const workspaces = async () => (await (await owner.get('/api/auth/workspaces')).json()).data as Array<{ id: string }>;
		expect((await workspaces()).some((workspace) => workspace.id === workspaceId)).toBe(true);

		await deleteCard.locator('#deleteWorkspacePassword').fill(fixtures.password);
		await trigger.click();
		await page.getByRole('dialog').getByRole('button', { name: 'Delete', exact: true }).click();
		await expect(page).toHaveURL(/\/app$/);
		await expect.poll(async () => (await workspaces()).some((workspace) => workspace.id === workspaceId)).toBe(false);
	});
});

test.describe('workspace activity', () => {
	test.use({ storageState: authFile('owner') });

	test('@core keeps the table columns stable when details expand', async ({ page, apiAs }, testInfo) => {
		const owner = await apiAs('owner');
		const suffix = uniqueSuffix(testInfo);
		const name = `E2E Activity ${suffix}`;
		const created = await owner.post('/api/auth/workspaces/create', { data: { name, color: '#123456', description: '' } });
		expect(created.ok()).toBeTruthy();
		const workspaceId = (await created.json()).data.id as string;
		// an update writes an activity row with a Details payload
		await owner.post(`/api/auth/${workspaceId}/workspace/update`, { data: { name: `${name} updated`, color: '#123456', description: '' } });

		await page.goto(`/app/${workspaceId}/admin?tab=activity`);
		await expect(page.getByRole('heading', { name: 'Workspace Activity' })).toBeVisible();

		// the activity row is written asynchronously: reload until the feed has
		// a row with details instead of asserting on a stale empty page
		await expect(async () => {
			if ((await page.getByRole('button', { name: 'Details' }).count()) === 0) await page.reload();
			await expect(page.getByRole('button', { name: 'Details' }).first()).toBeVisible({ timeout: 5_000 });
		}).toPass({ timeout: 60_000 });

		const headers = page.getByRole('table').locator('thead th');
		await expect(headers.first()).toHaveText('Level');
		const positions = async () => headers.evaluateAll((cells) => cells.map((cell) => Math.round(cell.getBoundingClientRect().x)));
		const before = await positions();

		await page.getByRole('button', { name: 'Details' }).first().click();
		await expect(page.getByRole('button', { name: 'Close' }).first()).toBeVisible();

		const after = await positions();
		expect(after).toHaveLength(before.length);
		after.forEach((x, index) => expect(Math.abs(x - before[index])).toBeLessThan(10));
	});
});

test.describe('workspace home hydration', () => {
	test.use({ storageState: authFile('owner') });

	test('@core reloading the workspace home logs no hydration error', async ({ page, fixtures }) => {
		const errors: string[] = [];
		page.on('pageerror', (error) => errors.push(error.message));
		page.on('console', (message) => {
			if (message.type() === 'error') errors.push(message.text());
		});

		await page.goto(`/app/${fixtures.workspace.id}`);
		await expect(page.getByRole('heading', { name: 'Apps and Services' })).toBeVisible();
		await page.reload();
		await expect(page.getByRole('heading', { name: 'Apps and Services' })).toBeVisible();

		expect(errors.filter((error) => /hydrat|Minified React error #(418|423|425)/i.test(error))).toEqual([]);
	});
});

test.describe('workspace lifecycle', () => {
	test.use({ storageState: authFile('owner') });

	test('@core deleting a workspace closes its forms', async ({ page, fixtures, apiAs }, testInfo) => {
		const owner = await apiAs('owner');
		const name = `E2E Closed Forms ${uniqueSuffix(testInfo)}`;
		const created = await owner.post('/api/auth/workspaces/create', { data: { name, color: '#123456', description: '' } });
		expect(created.ok()).toBeTruthy();
		const workspaceId = (await created.json()).data.id as string;

		const formId = await createForm(owner, workspaceId, { title: 'E2E closing form' });
		await page.goto(`/app/${workspaceId}/forms/${formId}`);
		await expect(page.getByLabel('Full name')).toBeVisible();

		expect((await owner.post(`/api/auth/${workspaceId}/workspace/delete`, { data: { password: fixtures.password } })).ok()).toBeTruthy();

		// the anonymous link must stop serving the form
		await page.goto(`/app/${workspaceId}/forms/${formId}`);
		await expect(page.getByLabel('Full name')).toHaveCount(0);
		expect((await owner.get(`/api/${workspaceId}/forms/one/${formId}`)).status()).not.toBe(200);
	});

	test('@core transferring ownership keeps every member', async ({ fixtures, apiAs, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const owner = await apiAs('owner');
		const created = await owner.post('/api/auth/workspaces/create', { data: { name: `E2E Transfer ${suffix}`, color: '#123456', description: '' } });
		expect(created.ok()).toBeTruthy();
		const workspaceId = (await created.json()).data.id as string;

		const email = `e2e-tr-${suffix}@bizmate.test`;
		expect((await owner.post(`/api/auth/${workspaceId}/invites/send`, { data: { email } })).ok()).toBeTruthy();
		const token = await tokenFromMailbox(email, /inviteToken=([^"&\s]+)/);
		const invitee = await registerUser(baseURL, { name: `E2E Transfer Invitee ${suffix}`, email, password: fixtures.password });
		const inviteeApi = await apiAs(invitee.state);

		const invites = await (await inviteeApi.get('/api/auth/invites/all')).json();
		const inviteId = (invites.data as Array<{ invite_id: string }>)[0].invite_id;
		expect((await inviteeApi.post('/api/auth/invites/respond', { data: { inviteId, token, accepted: true } })).ok()).toBeTruthy();

		expect((await owner.post(`/api/auth/${workspaceId}/workspace/transfer-ownership`, { data: { userId: invitee.id } })).ok()).toBeTruthy();

		// the old owner stays a member: only the owner changes
		const users = await (await inviteeApi.get(`/api/auth/${workspaceId}/users/all?page=1&limit=15`)).json();
		const emails = (users.data.docs as Array<{ email: string }>).map((user) => user.email);
		expect(emails).toEqual(expect.arrayContaining([fixtures.users.owner.email, email]));

		// cleanup as the new owner
		await inviteeApi.post(`/api/auth/${workspaceId}/workspace/delete`, { data: { password: fixtures.password } });
	});
});

test.describe('workspace routing', () => {
	test.use({ storageState: authFile('member') });

	test('an unknown workspace id renders the not-found page', async ({ page }) => {
		await page.goto('/app/00000000-0000-0000-0000-000000000001');
		await expect(page.getByRole('heading', { name: 'Workspace not found' })).toBeVisible();
	});

	test('a malformed workspace id renders the not-found page', async ({ page }) => {
		await page.goto('/app/not-a-workspace');
		await expect(page.getByRole('heading', { name: 'Workspace not found' })).toBeVisible();
	});
});
