import { originOf, type StorageState } from './fixtures';
import { tokenFromMailbox } from './mailbox';
import { request as playwrightRequest } from '@playwright/test';

export type RegisteredUser = {
	id: string;
	name: string;
	email: string;
	password: string;
	state: StorageState;
};

// Registers a unique user through the public API, verifies the address from the
// delivered email and logs in. Registration alone opens no session: the address
// must be verified first. Used when a flow needs a fresh account (invitee,
// password reset, extra workspace member) without a full UI registration.
export async function registerUser(baseURL: string | undefined, data: { name: string; email: string; password: string }): Promise<RegisteredUser> {
	const context = await playwrightRequest.newContext({
		baseURL,
		ignoreHTTPSErrors: true,
		extraHTTPHeaders: { Origin: originOf(baseURL), 'Accept-Language': 'en' },
	});
	try {
		const response = await context.post('/api/auth/register', { data });
		if (!response.ok()) throw new Error(`register failed for ${data.email}: ${response.status()} ${await response.text()}`);

		const token = await tokenFromMailbox(data.email, /verify-email\?token=([^"&\s]+)/);
		const verify = await context.post('/api/auth/verify-email', { data: { token } });
		if (!verify.ok()) throw new Error(`verify failed for ${data.email}: ${verify.status()} ${await verify.text()}`);

		const login = await context.post('/api/auth/login', { data: { email: data.email, password: data.password } });
		if (!login.ok()) throw new Error(`login failed for ${data.email}: ${login.status()} ${await login.text()}`);
		const body = await login.json();
		return { ...data, id: body.data.id, state: await context.storageState() };
	} finally {
		await context.dispose();
	}
}
