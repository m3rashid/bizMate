import { AUTH_DIR, authFile, loadFixtures } from './fixtures';
import { request, type FullConfig } from '@playwright/test';
import fs from 'node:fs';

// Logs in once per seeded role through the API and saves the token cookie as
// storageState. Specs reuse those files instead of driving the login form.
export default async function globalSetup(config: FullConfig) {
	const baseURL = config.projects[0].use.baseURL;
	if (!baseURL) throw new Error('playwright config has no baseURL');

	const fixtures = loadFixtures();
	fs.mkdirSync(AUTH_DIR, { recursive: true });

	for (const [role, user] of Object.entries(fixtures.users)) {
		const api = await request.newContext({ baseURL, ignoreHTTPSErrors: true });
		try {
			const response = await api.post('/api/auth/login', {
				data: { email: user.email, password: user.password },
			});
			if (!response.ok()) {
				throw new Error(`login failed for ${role} (${user.email}): ${response.status()} ${await response.text()}`);
			}
			await api.storageState({ path: authFile(role) });
		} finally {
			await api.dispose();
		}
	}
}
