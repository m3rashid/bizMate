import { createHash, randomUUID } from 'node:crypto';
import { authFile, expect, originOf, test } from './fixtures';

// Agent surfaces needing no LLM provider: access gating, admin settings, creation, OAuth consent/connect/revoke and read-only screens; provider-backed run/approval flows need a stack with a model.

test.describe('agent access gating', () => {
	test.use({ storageState: authFile('member') });

	test('@core a member can open the agent surfaces', async ({ page, fixtures }) => {
		await page.goto(`/app/${fixtures.workspace.id}/approvals`);
		await expect(page.getByText('Sorry, you are not authorized to view this page')).toHaveCount(0);
		// exact: substring matching would also match the "No pending approvals" heading
		await expect(page.getByRole('heading', { name: 'Approvals', exact: true })).toBeVisible();
	});
});

test.describe('agent surfaces', () => {
	test.use({ storageState: authFile('owner') });

	test('@core admin enables agents and approves a dynamic client with scopes', async ({ page, fixtures, apiAs }) => {
		const api = await apiAs('owner');
		const workspaceId = fixtures.workspace.id;
		const clientName = `E2E client ${Date.now()}`;
		const registration = await api.post('/api/oauth/register', {
			data: { client_name: clientName, redirect_uris: [`${originOf()}/e2e-oauth-callback`] },
		});
		expect(registration.ok()).toBeTruthy();

		await page.goto(`/app/${workspaceId}/admin?tab=agents`);
		await page.getByLabel('Enable agents in this workspace').check();
		await page.getByRole('button', { name: 'Save' }).first().click();
		await expect(page.getByText('Agent settings saved')).toBeVisible();

		const pending = page.locator('li').filter({ hasText: clientName });
		await expect(pending).toBeVisible();
		await pending.getByRole('button', { name: 'Approve' }).click();
		await expect(page.getByText('External client approved')).toBeVisible();
		await expect(page.locator('li').filter({ hasText: clientName }).getByText('mcp:read')).toBeVisible();
	});

	test('@core the default agent is provisioned and appears in the panel', async ({ page, fixtures, apiAs }) => {
		const api = await apiAs('owner');
		const workspaceId = fixtures.workspace.id;
		const policy = await api.post(`/api/${workspaceId}/agents/settings/policy`, {
			data: {
				enabled: true,
				external_policy: 'allowlist',
				pool_limit: 100,
				background_enabled: false,
				background_limit: 0,
				forbidden_object_types: [],
				approval_floor: [],
			},
		});
		expect(policy.ok()).toBeTruthy();

		await page.goto(`/app/${workspaceId}`);
		await page.getByRole('button', { name: 'Ask the agent' }).click();

		// the panel is the aside: getByLabel('Agent') also matches the "Ask the agent" and "Agent settings" buttons
		const panel = page.getByRole('complementary', { name: 'Agent' });
		await expect(panel).toBeVisible();
		await expect(panel.getByText('No agent yet')).toHaveCount(0);
		// enabled depends on seeded credits (budgetExhausted), not on provisioning; the usage specs cover budget state
		await expect(panel.getByPlaceholder('Ask a question or describe a task')).toBeVisible();
	});

	test('@core the approval inbox and usage screen render their empty states', async ({ page, fixtures }) => {
		await page.goto(`/app/${fixtures.workspace.id}/approvals`);
		await expect(page.getByText('No pending approvals')).toBeVisible();

		await page.goto(`/app/${fixtures.workspace.id}/usage`);
		await expect(page.getByRole('heading', { name: 'Usage' })).toBeVisible();
		await expect(page.getByText('Workspace pool')).toBeVisible();
		await expect(page.getByText('Background runs')).toBeVisible();
	});

	test('@core consent connects an MCP client and the connection can be revoked', async ({ page, fixtures, apiAs }) => {
		const api = await apiAs('owner');
		const workspaceId = fixtures.workspace.id;
		const redirectUri = `${originOf()}/e2e-oauth-callback`;
		const clientName = `E2E consent ${Date.now()}`;
		const registration = await api.post('/api/oauth/register', {
			data: { client_name: clientName, redirect_uris: [redirectUri] },
		});
		expect(registration.ok()).toBeTruthy();
		const client = await registration.json();
		const allowed = await api.post(`/api/${workspaceId}/agents/settings/clients/allow`, {
			data: { client_id: client.client_id, max_scopes: ['mcp:read'], require_approval: false },
		});
		expect(allowed.ok()).toBeTruthy();

		const verifier = randomUUID().replaceAll('-', '') + randomUUID().replaceAll('-', '');
		const challenge = createHash('sha256').update(verifier).digest('base64url');
		const resource = `${originOf()}/mcp`;
		const params = new URLSearchParams({
			response_type: 'code',
			client_id: client.client_id,
			redirect_uri: redirectUri,
			scope: 'mcp:read',
			state: 'e2e',
			code_challenge: challenge,
			code_challenge_method: 'S256',
			resource,
		});

		await page.goto(`/oauth/authorize?${params.toString()}`);
		await page.getByRole('button', { name: 'Approve connection' }).click();
		await page.waitForURL(/e2e-oauth-callback\?code=/);
		const code = new URL(page.url()).searchParams.get('code');
		expect(code).toBeTruthy();

		// the code is a real grant: exchanging it yields a hashed-server token
		const exchange = await api.post('/api/oauth/token', {
			form: {
				grant_type: 'authorization_code',
				code: code!,
				redirect_uri: redirectUri,
				client_id: client.client_id,
				code_verifier: verifier,
				resource,
			},
		});
		expect(exchange.ok()).toBeTruthy();
		const tokens = await exchange.json();
		expect(tokens.access_token).toMatch(/^bzm_at_/);

		await page.goto(`/app/${workspaceId}/connections`);
		const row = page.locator('li').filter({ hasText: clientName });
		await expect(row.getByText('Active')).toBeVisible();
		await row.getByRole('button', { name: 'Revoke' }).click();
		await expect(page.getByText('Connection revoked')).toBeVisible();
		await expect(page.locator('li').filter({ hasText: clientName }).getByText('Revoked')).toBeVisible();
	});
});
