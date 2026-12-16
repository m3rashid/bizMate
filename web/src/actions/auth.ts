'use server';

import { CookieUser } from '@/utils/types';
import { cookies } from 'next/headers';

export async function getSessionCookie() {
	const cookieStore = await cookies();
	return cookieStore.get('token')?.value;
}

export async function getUserFromCookie(): Promise<CookieUser | null> {
	try {
		const token = await getSessionCookie();
		if (!token) return null;
		const base64Url = token.split(' ')[1].split('.')[1];
		const base64 = base64Url.replace(/-/g, '+').replace(/_/g, '/');
		const padded = base64.padEnd(base64.length + ((4 - (base64.length % 4)) % 4), '=');
		const jsonPayload = decodeURIComponent(atob(padded));
		return JSON.parse(jsonPayload);
	} catch {
		// a malformed or truncated cookie is a logged-out state, never a 500
		return null;
	}
}

export async function logout() {
	const cookieStore = await cookies();
	cookieStore.delete('token');
}
