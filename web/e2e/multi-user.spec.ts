import { expect, test, uniqueSuffix, type StorageState } from './fixtures';
import { request as playwrightRequest } from '@playwright/test';

// Both scenarios mutate workspace state (invite acceptance, role assignment),
// so they run serially. Each one creates its own entities with a unique suffix.
test.describe.configure({ mode: 'serial' });

test.describe('multi-user scenarios', () => {
	test('invitee accepts while the inviter has the workspace open', async ({ fixtures, pageAs, apiAs, baseURL }, testInfo) => {
		const suffix = uniqueSuffix(testInfo);
		const email = `e2e-invitee-${suffix}@bizmate.test`;

		// register the invitee: the invite is addressed to this exact email
		const anonymous = await playwrightRequest.newContext({
			baseURL,
			ignoreHTTPSErrors: true,
			extraHTTPHeaders: { Origin: baseURL ?? 'https://bizmate.test' },
		});
		let inviteeState: StorageState;
		try {
			const register = await anonymous.post('/api/auth/register', {
				data: { name: `E2E Invitee ${suffix}`, email, password: fixtures.password },
			});
			expect(register.status()).toBe(200);
			inviteeState = await anonymous.storageState();
		} finally {
			await anonymous.dispose();
		}
		expect(
			inviteeState.cookies.some((cookie) => cookie.name === 'token'),
			'registration returned no session'
		).toBe(true);

		const owner = await apiAs('owner');
		const sent = await owner.post(`/api/auth/${fixtures.workspace.id}/invites/send`, { data: { email } });
		expect(sent.status()).toBe(200);
		const token = await inviteTokenFromMailbox(email);

		const ownerPage = await pageAs('owner');
		const inviteePage = await pageAs(inviteeState);

		await ownerPage.goto(`/app/${fixtures.workspace.id}/hr?tab=users&page=1`);
		await expect(ownerPage.getByRole('heading', { name: 'Users', exact: true })).toBeVisible();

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

		// the inviter's user list now contains the new member
		await ownerPage.reload();
		await expect(ownerPage.getByText(email).first()).toBeVisible();

		// and the invitee can use the workspace they just joined
		const forms = await (await apiAs(inviteeState)).get(`/api/${fixtures.workspace.id}/forms/all?page=1&limit=15`);
		expect(forms.status()).toBe(200);

		await inviteePage.goto(`/app/${fixtures.workspace.id}`);
		await expect(inviteePage.getByRole('heading', { name: 'People', exact: true })).toBeVisible();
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

// The E2E stack catches SES mail in LocalStack. Reading the invite link from
// the delivered email keeps the flow black-box (no test-only token minting).
// Delivery is asynchronous, so the mailbox is polled. Plain fetch is used
// because LocalStack rejects the browser Origin header the API context sends.
async function inviteTokenFromMailbox(email: string): Promise<string> {
	type Mail = {
		Destination?: { ToAddresses?: string[] };
		Body?: { html_part?: string; text_part?: string };
	};

	let token: string | undefined;
	await expect
		.poll(
			async () => {
				const mailbox = await fetch('http://localstack:4566/_aws/ses');
				if (!mailbox.ok) return undefined;
				const messages = ((await mailbox.json()).messages ?? []) as Mail[];
				const mail = [...messages].reverse().find((message) => (message.Destination?.ToAddresses ?? []).includes(email));
				const html = mail?.Body?.html_part ?? mail?.Body?.text_part ?? '';
				token = html.match(/inviteToken=([^"&\s]+)/)?.[1];
				return token;
			},
			{ timeout: 30_000, message: `no invite email delivered to ${email}` }
		)
		.toBeTruthy();

	return decodeURIComponent(token!);
}
