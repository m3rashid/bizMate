import { expect, findUserPage, test, uniqueSuffix, type StorageState } from './fixtures';
import { registerUser } from './accounts';
import { tokenFromMailbox } from './mailbox';

// Both scenarios mutate workspace state (invite acceptance, role assignment),
// so they run serially. Each one creates its own entities with a unique suffix.
test.describe.configure({ mode: 'serial' });

test.describe('multi-user scenarios', () => {
	test('invitee accepts while the inviter has the workspace open', async ({ fixtures, pageAs, apiAs, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const email = `e2e-invitee-${suffix}@bizmate.test`;

		// register the invitee: the invite is addressed to this exact email.
		// Registration alone opens no session, so the helper verifies the address
		// from the delivered email and logs in.
		const invitee = await registerUser(baseURL, { name: `E2E Invitee ${suffix}`, email, password: fixtures.password });
		const inviteeState: StorageState = invitee.state;

		const owner = await apiAs('owner');
		const sent = await owner.post(`/api/auth/${fixtures.workspace.id}/invites/send`, { data: { email } });
		expect(sent.status()).toBe(200);
		const token = await tokenFromMailbox(email, /inviteToken=([^"&\s]+)/);

		const ownerPage = await pageAs('owner');
		const inviteePage = await pageAs(inviteeState);

		await ownerPage.goto(`/app/${fixtures.workspace.id}/hr?tab=users&page=1`);
		await expect(ownerPage.getByRole('heading', { name: 'Members', exact: true })).toBeVisible();

		await inviteePage.goto(`/app?inviteToken=${encodeURIComponent(token)}`);
		const accepted = inviteePage.waitForResponse(
			(response) => response.url().includes('/api/auth/invites/respond') && response.request().method() === 'POST'
		);
		const [acceptResponse] = await Promise.all([
			accepted,
			inviteePage.getByRole('button', { name: 'Accept', exact: true }).click(),
			ownerPage.reload(),
		]);
		expect(acceptResponse.status()).toBe(200);

		// the member list can lag the accepted invite and the new member may be
		// on any page: find them through the API, then retry the page
		let userPage = 1;
		await expect(async () => {
			userPage = await findUserPage(owner, fixtures.workspace.id, email);
		}).toPass({ timeout: 30_000 });
		await expect(async () => {
			await ownerPage.goto(`/app/${fixtures.workspace.id}/hr?tab=users&page=${userPage}`);
			await expect(ownerPage.getByText(email).first()).toBeVisible({ timeout: 5_000 });
		}).toPass({ timeout: 60_000 });

		const forms = await (await apiAs(inviteeState)).get(`/api/${fixtures.workspace.id}/forms/all?page=1&limit=15`);
		expect(forms.status()).toBe(200);

		await inviteePage.goto(`/app/${fixtures.workspace.id}`);
		await expect(inviteePage.getByRole('heading', { name: 'Members', exact: true })).toBeVisible();
	});

	test('admin assigns a role while the member is browsing', async ({ fixtures, pageAs, apiAs }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const workspaceId = fixtures.workspace.id;
		const memberId = fixtures.users.member.id;
		const roleName = `E2E Multi User Role ${suffix}`;
		const admin = await apiAs('admin');

		const create = await admin.post(`/api/${workspaceId}/permissions/roles/create`, {
			data: {
				name: roleName,
				description: 'created by the multi-user spec',
				workspaceId,
				permissions: [{ object_type: 'form', level: 2 }],
			},
		});
		expect(create.status()).toBe(200);

		const rolesResponse = await admin.get(`/api/${workspaceId}/permissions/roles/all?page=1&limit=50`);
		expect(rolesResponse.status()).toBe(200);
		const role = ((await rolesResponse.json()).data.docs as Array<{ id: string; name: string }>).find((entry) => entry.name === roleName);
		expect(role, 'created role is missing from the roles list').toBeTruthy();

		try {
			const memberPage = await pageAs('member');
			const browsing = memberPage.goto(`/app/${workspaceId}/hr?tab=roles&page=1`);

			// the assignment runs while the member's page is loading
			const assign = admin.post(`/api/${workspaceId}/permissions/roles/add-user`, {
				data: { userId: memberId, roleId: role!.id },
			});
			const [assignResponse] = await Promise.all([assign, browsing]);
			expect(assignResponse.status()).toBe(200);

			const memberApi = await apiAs('member');
			const memberRoles = await memberApi.get(`/api/${workspaceId}/permissions/user-roles/${memberId}/all`);
			expect(memberRoles.status()).toBe(200);
			expect(((await memberRoles.json()).data as Array<{ id: string }>).some((entry) => entry.id === role!.id)).toBe(true);

			await memberPage.reload();
			await expect(memberPage.getByText(roleName, { exact: true }).first()).toBeVisible();
		} finally {
			await admin.post(`/api/${workspaceId}/permissions/roles/remove-user`, {
				data: { userId: memberId, roleId: role!.id },
			});
			await admin.post(`/api/${workspaceId}/permissions/roles/delete`, { data: { roleId: role!.id } });
		}
	});
});
