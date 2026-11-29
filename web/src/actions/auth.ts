'use server';

import { CookieUser } from '@/utils/types';
import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';

export async function getSessionCookie() {
	const cookieStore = await cookies();
	return cookieStore.get('token')?.value;
}

export async function getUserFromCookie(): Promise<CookieUser | null> {
	const token = await getSessionCookie();
	if (!token) return null;
	const base64Url = token.split(' ')[1].split('.')[1];
	const base64 = base64Url.replace(/-/g, '+').replace(/_/g, '/');
	const jsonPayload = decodeURIComponent(atob(base64));
	return JSON.parse(jsonPayload);
}

export async function logout() {
	const cookieStore = await cookies();
	cookieStore.delete('token');
	redirect('/auth/login');
}
