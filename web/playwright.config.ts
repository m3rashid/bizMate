import { defineConfig, devices } from '@playwright/test';

// Runs against the full stack in docker-compose.test.yml: one origin,
// https://bizmate.test, served by Caddy with an internal (self-signed) CA.
export default defineConfig({
	testDir: './e2e',
	globalSetup: './e2e/global-setup.ts',
	fullyParallel: true,
	forbidOnly: !!process.env.CI,
	retries: 0,
	workers: process.env.PLAYWRIGHT_WORKERS ? Number(process.env.PLAYWRIGHT_WORKERS) : process.env.CI ? 4 : undefined,
	reporter: 'list',
	timeout: 90_000,
	expect: { timeout: 15_000 },
	use: {
		baseURL: 'https://bizmate.test',
		ignoreHTTPSErrors: true,
		trace: 'retain-on-failure',
		video: 'retain-on-failure',
		screenshot: 'only-on-failure',
	},
	projects: [
		{ name: 'chromium', use: { ...devices['Desktop Chrome'] } },
		{ name: 'firefox', use: { ...devices['Desktop Firefox'] } },
		{ name: 'webkit', use: { ...devices['Desktop Safari'] } },
	],
});
