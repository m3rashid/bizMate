import { originOf, type StorageState } from './fixtures';
import { request as playwrightRequest } from '@playwright/test';

export type RegisteredUser = {
	id: string;
	name: string;
	email: string;
	password: string;
	state: StorageState;
};

// Registers a unique user through the public API and returns their
// authenticated storage state. Used when a flow needs a fresh account
// (invitee, password reset, extra workspace member) without paying for a full
// UI registration every time.
export async function registerUser(baseURL: string | undefined, data: { name: string; email: string; password: string }): Promise<RegisteredUser> {
	const context = await playwrightRequest.newContext({
		baseURL,
		ignoreHTTPSErrors: true,
		extraHTTPHeaders: { Origin: originOf(baseURL), 'Accept-Language': 'en' },
	});
	try {
		const response = await context.post('/api/auth/register', { data });
		if (!response.ok()) throw new Error(`register failed for ${data.email}: ${response.status()} ${await response.text()}`);
		const body = await response.json();
		return { ...data, id: body.data.id, state: await context.storageState() };
	} finally {
		await context.dispose();
	}
}
