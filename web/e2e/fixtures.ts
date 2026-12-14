import {
	expect,
	request as playwrightRequest,
	test as base,
	type APIRequestContext,
	type BrowserContext,
	type Locator,
	type Page,
	type TestInfo,
} from '@playwright/test';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

// fixtures.json is written by infra/seed and mounted read-only into the
// Playwright container (see docker-compose.test.yml).
export const FIXTURES_PATH = process.env.E2E_FIXTURES_PATH ?? '/fixtures/fixtures.json';

// Storage states are written once by global-setup and reused by every worker.
export const AUTH_DIR = process.env.E2E_AUTH_DIR ?? path.join(__dirname, '.auth');

export type FixtureUser = {
	id: string;
	name: string;
	email: string;
	password: string;
	role: string;
};

export type FixtureInvite = {
	target: string;
	id: string;
	workspaceId: string;
	email: string;
	token: string;
	acceptPath: string;
};

export type FixturesData = {
	version: number;
	scale: number;
	seed: number;
	password: string;
	workspace: { id: string; name: string };
	users: Record<string, FixtureUser>;
	invites: FixtureInvite[];
	passwordReset: { userId: string; email: string; token: string; resetPath: string };
	sampleFormId: string;
	sampleCalendarEventId: string;
	counts: Record<string, number>;
};

export type StorageState = Awaited<ReturnType<APIRequestContext['storageState']>>;
export type Session = string | StorageState;

export function loadFixtures(): FixturesData {
	return JSON.parse(fs.readFileSync(FIXTURES_PATH, 'utf8')) as FixturesData;
}

// Runs one statement against the stack's Postgres (psql ships in the e2e
// image). Used to backdate rows a test cannot age through the clock.
export function runSql(sql: string) {
	const uri = process.env.POSTGRES_URI;
	if (!uri) throw new Error('POSTGRES_URI is not set');
	execFileSync('psql', [uri, '-v', 'ON_ERROR_STOP=1', '-c', sql], { stdio: 'pipe' });
}

// Role keys come from the seeder's users map: owner, admin, member, viewer, invitee, ...
export function roles(fixtures: FixturesData): string[] {
	return Object.keys(fixtures.users);
}

export function authFile(role: string): string {
	return path.join(AUTH_DIR, `${role}.json`);
}

export function resolveSession(session: Session): string | StorageState {
	return typeof session === 'string' ? authFile(session) : session;
}

export function originOf(baseURL?: string): string {
	return (baseURL ?? 'https://bizmate.test').replace(/\/+$/, '');
}

// findUserPage scans the paginated users API for a member's email, so specs
// never assume the new member landed on page 1.
export async function findUserPage(api: APIRequestContext, workspaceId: string, email: string, limit = 15): Promise<number> {
	for (let pageNo = 1; pageNo <= 100; pageNo++) {
		const body = await (await api.get(`/api/auth/${workspaceId}/users/all?page=${pageNo}&limit=${limit}`)).json();
		const docs = body.data.docs as Array<{ email: string }>;
		if (docs.some((user) => user.email === email)) return pageNo;
		if (!body.data.hasNextPage) break;
	}
	throw new Error(`user ${email} not found in the users list`);
}

// One id per worker process, so reruns on the same stack never reuse rows.
const runId = `${Date.now().toString(36)}${Math.floor(Math.random() * 1e6).toString(36)}`.slice(0, 6);

// Unique per test invocation and per worker: safe to embed in names, emails
// and other written entities so parallel tests never share a row. Kept short:
// role names are limited to 50 characters in Postgres.
export function uniqueSuffix(testInfo: TestInfo): string {
	const project = testInfo.project.name.replace(/[^a-zA-Z0-9]+/g, '').slice(0, 4);
	// a retry must not collide with the rows its previous attempt created
	const retry = testInfo.retry ? `r${testInfo.retry}` : '';
	return `${project}-${testInfo.workerIndex}-${testInfo.testId.slice(0, 8)}-${runId}${retry}`;
}

// HeadlessUI dialogs animate in. Clicking a control while the panel is still
// moving can land on the backdrop and dismiss the dialog instead, so specs wait
// until the panel's bounding box stops changing before interacting with it.
export async function waitForSettled(locator: Locator) {
	await expect(locator).toBeVisible();
	let previous: Awaited<ReturnType<Locator['boundingBox']>> = null;
	await expect(async () => {
		const current = await locator.boundingBox();
		const last = previous;
		// update before asserting: a thrown matcher must not freeze the sample
		previous = current;
		expect(current, 'panel keeps moving').toEqual(last);
	}).toPass({ timeout: 10_000, intervals: [250] });
}

type HarnessFixtures = {
	fixtures: FixturesData;
	// APIRequestContext authenticated as a role (or carrying a provided state).
	apiAs: (session: Session) => Promise<APIRequestContext>;
	// Browser page authenticated as a role (or carrying a provided state).
	pageAs: (session: Session) => Promise<Page>;
};

export const test = base.extend<HarnessFixtures>({
	// oxlint-disable-next-line no-empty-pattern
	fixtures: async ({}, provide) => {
		await provide(loadFixtures());
	},

	apiAs: async ({ baseURL }, provide) => {
		const contexts: APIRequestContext[] = [];
		const cache = new Map<string, APIRequestContext>();

		await provide(async (session) => {
			const key = typeof session === 'string' ? session : JSON.stringify(session);
			const cached = cache.get(key);
			if (cached) return cached;

			const context = await playwrightRequest.newContext({
				baseURL,
				ignoreHTTPSErrors: true,
				storageState: resolveSession(session),
				// cookie auth is CSRF-checked for unsafe methods: the backend
				// requires the browser's Origin on every mutation
				extraHTTPHeaders: { Origin: originOf(baseURL), 'Accept-Language': 'en' },
			});
			cache.set(key, context);
			contexts.push(context);
			return context;
		});

		await Promise.all(contexts.map((context) => context.dispose()));
	},

	pageAs: async ({ browser, baseURL }, provide) => {
		const contexts: BrowserContext[] = [];
		const cache = new Map<string, Page>();

		await provide(async (session) => {
			const key = typeof session === 'string' ? session : JSON.stringify(session);
			const cached = cache.get(key);
			if (cached) return cached;

			const context = await browser.newContext({
				baseURL,
				ignoreHTTPSErrors: true,
				storageState: resolveSession(session),
			});
			const page = await context.newPage();
			cache.set(key, page);
			contexts.push(context);
			return page;
		});

		await Promise.all(contexts.map((context) => context.close()));
	},
});

export { expect };
