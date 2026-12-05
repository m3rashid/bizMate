import { isUuid, sessionTokenExpired } from './utils/helpers';
import { NextResponse } from 'next/server';
import type { NextRequest } from 'next/server';

// fetch-based (Edge-runtime safe; axios must stay out of middleware)
async function checkWorkspace(workspaceId: string) {
	try {
		const res = await fetch(`${process.env.NEXT_PUBLIC_BACKEND_API}/auth/${workspaceId}/check-workspace`);
		if (!res.ok) return null;
		return await res.json();
	} catch {
		return null;
	}
}

async function checkIfWorkspaceIdIsValid(fullPath: string) {
	const pathParams = fullPath.split('/app')[1];
	if (!pathParams) {
		return true;
		//
		// it is the /app route
	} else {
		const workspaceId = pathParams.split('/')[1];
		if (!isUuid(workspaceId)) return false;
		const res = await checkWorkspace(workspaceId);
		return !!res;
	}
}

async function checkSession(sessionCookie: string) {
	try {
		const res = await fetch(`${process.env.NEXT_PUBLIC_BACKEND_API}/auth/user`, {
			headers: { Authorization: sessionCookie },
		});

		if (res.ok) return null;
		return res.headers.get('set-cookie') || '';
	} catch {
		return '';
	}
}

// only bounce back to an app path, never to an attacker-supplied origin
function nextAppPath(request: NextRequest) {
	const next = request.nextUrl.searchParams.get('next');
	if (!next || !next.startsWith('/app')) return null;
	try {
		const url = new URL(next, request.url);
		if (url.origin !== request.nextUrl.origin) return null;
		if (url.pathname !== '/app' && !url.pathname.startsWith('/app/')) return null;
		return url.pathname + url.search;
	} catch {
		return null;
	}
}

export async function middleware(request: NextRequest) {
	const path = request.nextUrl.pathname;
	const sessionCookie = request.cookies.get('token')?.value || null;
	const isUserLoggedIn = !!sessionCookie && !sessionTokenExpired(sessionCookie);

	const loggedOutPaths = ['/auth/login', '/auth/register', '/auth/forgot-password', '/auth/reset-password'];
	const publicPaths = ['/', '/about', '/changelogs', '/feedback', '/pricing', '/terms', '/privacy', '/contact'];

	if (path.includes('/forms')) {
		const formParams = path.split('/forms')[1].split('/'); // ['', 'formId', 'something'?]
		if (formParams.length === 2) {
			const isWorkspaceValid = await checkIfWorkspaceIdIsValid(path);
			if (!isWorkspaceValid) return NextResponse.rewrite(new URL('/app/not-found', request.url));
			return NextResponse.next(); // do not check for login on the form fillup page
		}
	}

	if (isUserLoggedIn) {
		if (!loggedOutPaths.includes(path) && !path.includes('/app')) return NextResponse.next();

		const staleSessionCookies = await checkSession(sessionCookie);

		if (loggedOutPaths.includes(path)) {
			if (staleSessionCookies === null) return NextResponse.redirect(new URL(nextAppPath(request) ?? '/app', request.url));
			const res = NextResponse.next();
			if (staleSessionCookies) res.headers.set('set-cookie', staleSessionCookies);
			return res;
		}

		if (staleSessionCookies !== null) {
			const loginUrl = new URL('/auth/login', request.url);
			loginUrl.searchParams.set('next', path + request.nextUrl.search);
			const res = NextResponse.redirect(loginUrl);
			if (staleSessionCookies) res.headers.set('set-cookie', staleSessionCookies);
			return res;
		}

		const isWorkspaceValid = await checkIfWorkspaceIdIsValid(path);
		if (!isWorkspaceValid) return NextResponse.rewrite(new URL('/app/not-found', request.url));
		return NextResponse.next();
	} else {
		if (!publicPaths.includes(path)) {
			request.cookies.delete('token');
			if (loggedOutPaths.includes(path)) return NextResponse.next();
			const loginUrl = new URL('/auth/login', request.url);
			loginUrl.searchParams.set('next', path + request.nextUrl.search);
			return NextResponse.redirect(loginUrl);
		}
	}
}

export const config = {
	matcher: [
		'/',
		'/about',
		'/changelogs',
		'/feedback',
		'/pricing',
		'/terms',
		'/privacy',
		'/contact',
		//
		'/auth/login',
		'/auth/register',
		'/auth/forgot-password',
		'/auth/reset-password',
		//
		'/app',
		'/app/:workspaceId*',
	],
};
