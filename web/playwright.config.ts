import { defineConfig, devices } from '@playwright/test';

// Runs against the full stack in docker-compose.test.yml: one origin,
// https://bizmate.test, served by Caddy with an internal (self-signed) CA.
export default defineConfig({
	testDir: './e2e',
	fullyParallel: true,
	forbidOnly: !!process.env.CI,
	retries: 0,
	reporter: 'list',
	use: {
		baseURL: 'https://bizmate.test',
		ignoreHTTPSErrors: true,
		trace: 'on-first-retry',
	},
	projects: [
		{ name: 'chromium', use: { ...devices['Desktop Chrome'] } },
		{ name: 'firefox', use: { ...devices['Desktop Firefox'] } },
		{ name: 'webkit', use: { ...devices['Desktop Safari'] } },
	],
});
