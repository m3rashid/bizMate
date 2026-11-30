import { afterEach, describe, expect, it, vi } from 'vitest';
import { NextRequest } from 'next/server';

import { middleware } from './middleware';

function fakeSessionCookie() {
	const b64 = (o: object) => btoa(JSON.stringify(o)).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');

	// any locally-unexpired token: the middleware must not trust it, only the backend's verdict
	const jwt = `${b64({ alg: 'HS256', typ: 'JWT' })}.${b64({ exp: Math.floor(Date.now() / 1000) + 86400 })}.bogus`;
	return `token=Bearer ${jwt}`;
}

function requestTo(path: string) {
	return new NextRequest(`http://localhost:3000${path}`, { headers: { cookie: fakeSessionCookie() } });
}

const deletionCookie = 'token=; expires=Thu, 01 Jan 1970 00:00:00 GMT; domain=localhost; path=/';

afterEach(() => {
	vi.unstubAllGlobals();
});

describe('auth middleware gate', () => {
	it('redirects /app to login and forwards the backend deletion cookie on a rejected session', async () => {
		vi.stubGlobal(
			'fetch',
			vi.fn(async () => new Response(null, { status: 401, headers: { 'set-cookie': deletionCookie } })),
		);
		const res = await middleware(requestTo('/app'));
		expect(res.status).toBe(307);
		expect(res.headers.get('location')).toContain('/auth/login');
		expect(res.headers.get('set-cookie')).toBe(deletionCookie);
	});

	it('fails closed when the backend cannot be reached', async () => {
		vi.stubGlobal(
			'fetch',
			vi.fn(async () => {
				throw new Error('backend unreachable');
			}),
		);
		const res = await middleware(requestTo('/app'));
		expect(res.status).toBe(307);
		expect(res.headers.get('location')).toContain('/auth/login');
	});

	it('keeps a backend-approved session on /app', async () => {
		vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 200 })));
		const res = await middleware(requestTo('/app'));
		expect(res.status).toBe(200);
	});

	it('shows the login page (no bounce) for a rejected session, forwarding the deletion', async () => {
		vi.stubGlobal(
			'fetch',
			vi.fn(async () => new Response(null, { status: 401, headers: { 'set-cookie': deletionCookie } })),
		);
		const res = await middleware(requestTo('/auth/login'));
		expect(res.status).toBe(200);
		expect(res.headers.get('set-cookie')).toBe(deletionCookie);
	});

	it('bounces a backend-approved session away from the login page', async () => {
		vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 200 })));
		const res = await middleware(requestTo('/auth/login'));
		expect(res.status).toBe(307);
		expect(res.headers.get('location')).toContain('/app');
	});

	it('fails closed on a 500 verdict (deleted user), gating /app and showing the login page', async () => {
		vi.stubGlobal('fetch', vi.fn(async () => new Response(null, { status: 500 })));
		const login = await middleware(requestTo('/auth/login'));
		expect(login.status).toBe(200); // login page shown, no bounce to /app
		const app = await middleware(requestTo('/app'));
		expect(app.status).toBe(307);
		expect(app.headers.get('location')).toContain('/auth/login');
	});

	it('redirects cookie-less visitors to login without consulting the backend', async () => {
		const fetchSpy = vi.fn();
		vi.stubGlobal('fetch', fetchSpy);
		const res = await middleware(new NextRequest('http://localhost:3000/app'));
		expect(res.status).toBe(307);
		expect(res.headers.get('location')).toContain('/auth/login');
		expect(fetchSpy).not.toHaveBeenCalled();
	});
});
