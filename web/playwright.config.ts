import { defineConfig, devices } from '@playwright/test';

// Runs against the full stack in docker-compose.test.yml: one origin,
// https://bizmate.test, served by Caddy with an internal (self-signed) CA.
export default defineConfig({
	testDir: './e2e',
	globalSetup: './e2e/global-setup.ts',
	fullyParallel: true,
	forbidOnly: !!process.env.CI,
	// three browser engines share one stack; a lost click under load is retried
	retries: process.env.CI ? 1 : 0,
	// a retry-pass is still a failure: never let a flaky test exit 0
	failOnFlakyTests: true,
	workers: process.env.PLAYWRIGHT_WORKERS ? Number(process.env.PLAYWRIGHT_WORKERS) : process.env.CI ? 4 : undefined,
	reporter: process.env.CI ? [['list'], ['html', { open: 'never' }]] : 'list',
	timeout: 90_000,
	// three browser engines share one backend and database: allow for slow renders
	expect: { timeout: 30_000 },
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
