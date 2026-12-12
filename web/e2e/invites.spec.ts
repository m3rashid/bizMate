import { registerUser } from './accounts';
import { expect, test, uniqueSuffix } from './fixtures';
import { tokenFromMailbox } from './mailbox';

// Every scenario creates its own invitee email and invite row, so they are
// safe under fullyParallel; nothing here mutates the seeded actors.

test('@core an invited user accepts from the emailed link and joins with the Member role', async ({ fixtures, pageAs, apiAs, baseURL }, testInfo) => {
	const suffix = uniqueSuffix(testInfo);
	const email = `e2e-invite-${suffix}@bizmate.test`;
	const ownerPage = await pageAs('owner');

	await ownerPage.goto(`/app/${fixtures.workspace.id}/hr?tab=invitations`);
	await ownerPage.getByLabel('Member email').fill(email);
	await ownerPage.getByRole('button', { name: 'Send invitation' }).click();
	await expect(ownerPage.getByText('Invite sent successfully')).toBeVisible();

	// the invite email is really sent: read its token from the LocalStack mailbox
	const token = await tokenFromMailbox(email, /inviteToken=([^"&\s]+)/);
	const invitee = await registerUser(baseURL, { name: `E2E Invitee ${suffix}`, email, password: fixtures.password });
	const inviteePage = await pageAs(invitee.state);

	await inviteePage.goto(`/app?inviteToken=${encodeURIComponent(token)}`);
	await inviteePage.getByRole('button', { name: 'Accept', exact: true }).click();
	await expect(inviteePage.getByText('Invite accepted successfully')).toBeVisible();

	await expect(inviteePage.getByRole('button', { name: fixtures.workspace.name })).toBeVisible();
	await inviteePage.goto(`/app/${fixtures.workspace.id}`);
	await expect(inviteePage.getByRole('heading', { name: 'Members', exact: true })).toBeVisible();

	// and the default Member role was assigned, not just the membership row
	const inviteeApi = await apiAs(invitee.state);
	const rolesResponse = await inviteeApi.get(`/api/${fixtures.workspace.id}/permissions/user-roles/${invitee.id}/all`);
	expect(rolesResponse.status()).toBe(200);
	const roleNames = ((await rolesResponse.json()).data as Array<{ name: string }>).map((role) => role.name);
	expect(roleNames).toContain('Member');
});

test('@core an invite link survives sign-in', async ({ fixtures, page, pageAs, baseURL }, testInfo) => {
	const suffix = uniqueSuffix(testInfo);
	const email = `e2e-in-${suffix}@bizmate.test`;
	await registerUser(baseURL, { name: `E2E Invite Next ${suffix}`, email, password: fixtures.password });

	const ownerPage = await pageAs('owner');
	await ownerPage.goto(`/app/${fixtures.workspace.id}/hr?tab=invitations`);
	await ownerPage.getByLabel('Member email').fill(email);
	await ownerPage.getByRole('button', { name: 'Send invitation' }).click();
	await expect(ownerPage.getByText('Invite sent successfully')).toBeVisible();
	const token = await tokenFromMailbox(email, /inviteToken=([^"&\s]+)/);

	// signed out: the invite URL must be kept as the post-login destination
	await page.goto(`/app?inviteToken=${encodeURIComponent(token)}`);
	await expect(page).toHaveURL(/\/auth\/login\?next=/);
	await page.getByLabel(/^Email/).fill(email);
	await page.getByLabel(/^Password/).fill(fixtures.password);
	await page.getByRole('button', { name: 'Login', exact: true }).click();

	await expect(page).toHaveURL(/inviteToken=/);
	await expect(page.getByRole('button', { name: 'Accept', exact: true })).toBeVisible();
});

test('an invited user rejects and does not join the workspace', async ({ fixtures, pageAs, apiAs, baseURL }, testInfo) => {
	const suffix = uniqueSuffix(testInfo);
	const email = `e2e-reject-${suffix}@bizmate.test`;
	const inviter = await pageAs('owner');

	await inviter.goto(`/app/${fixtures.workspace.id}/hr?tab=invitations`);
	await inviter.getByLabel('Member email').fill(email);
	await inviter.getByRole('button', { name: 'Send invitation' }).click();
	await expect(inviter.getByText('Invite sent successfully')).toBeVisible();

	const token = await tokenFromMailbox(email, /inviteToken=([^"&\s]+)/);
	const invitee = await registerUser(baseURL, { name: `E2E Rejecter ${suffix}`, email, password: fixtures.password });
	const inviteePage = await pageAs(invitee.state);

	await inviteePage.goto(`/app?inviteToken=${encodeURIComponent(token)}`);
	await inviteePage.getByRole('button', { name: 'Reject', exact: true }).click();
	await expect(inviteePage.getByText('Invite rejected successfully')).toBeVisible();
	await expect(inviteePage.getByText('No pending invitations')).toBeVisible();
	await expect(inviteePage.getByRole('button', { name: fixtures.workspace.name })).toHaveCount(0);

	// rejecting deletes the invite row and grants no membership
	const inviteeApi = await apiAs(invitee.state);
	const forms = await inviteeApi.get(`/api/${fixtures.workspace.id}/forms/all?page=1&limit=15`);
	expect(forms.status()).toBe(401);
});
