import { isSupportedLanguage } from './translations/locale';
import { isUuid, sessionTokenExpired } from './utils/helpers';
import { NextResponse } from 'next/server';
import type { NextRequest } from 'next/server';

// fetch-based (Edge-runtime safe; axios must stay out of middleware)
function localeHeader(request: NextRequest) {
	const language = request.cookies.get('bizmate-locale')?.value;
	return isSupportedLanguage(language) ? language : 'en';
}

async function checkWorkspace(workspaceId: string, language: string) {
	try {
		const res = await fetch(`${process.env.NEXT_PUBLIC_BACKEND_API}/auth/${workspaceId}/check-workspace`, {
			headers: { 'Accept-Language': language },
		});
		if (!res.ok) return null;
		return await res.json();
	} catch {
		return null;
	}
}

async function checkIfWorkspaceIdIsValid(fullPath: string, language: string) {
	const pathParams = fullPath.split('/app')[1];
	if (!pathParams) {
		return true;
	} else {
		const workspaceId = pathParams.split('/')[1];
		// user-level pages under /app are not workspace-scoped
		if (workspaceId === 'account') return true;
		if (!isUuid(workspaceId)) return false;
		const res = await checkWorkspace(workspaceId, language);
		return !!res;
	}
}

async function checkSession(sessionCookie: string, language: string) {
	try {
		const res = await fetch(`${process.env.NEXT_PUBLIC_BACKEND_API}/auth/user`, {
			headers: { Authorization: sessionCookie, 'Accept-Language': language },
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
	const language = localeHeader(request);
	const sessionCookie = request.cookies.get('token')?.value || null;
	const isUserLoggedIn = !!sessionCookie && !sessionTokenExpired(sessionCookie);

	const recoveryPaths = ['/auth/forgot-password', '/auth/reset-password', '/auth/verify-email'];
	const loggedOutPaths = ['/auth/login', '/auth/register', ...recoveryPaths];
	const publicPaths = ['/', '/about', '/changelogs', '/support'];

	if (path.includes('/forms')) {
		const formParams = path.split('/forms')[1].split('/'); // ['', 'formId', 'something'?]
		if (formParams.length === 2) {
			const isWorkspaceValid = await checkIfWorkspaceIdIsValid(path, language);
			if (!isWorkspaceValid) return NextResponse.rewrite(new URL('/app/not-found', request.url));
			return NextResponse.next(); // do not check for login on the form fillup page
		}
	}

	if (isUserLoggedIn) {
		if (!loggedOutPaths.includes(path) && !path.includes('/app')) return NextResponse.next();

		const staleSessionCookies = await checkSession(sessionCookie, language);

		if (loggedOutPaths.includes(path)) {
			// recovery links must open with or without a session; only entry pages bounce to the app
			if (!recoveryPaths.includes(path) && staleSessionCookies === null)
				return NextResponse.redirect(new URL(nextAppPath(request) ?? '/app', request.url));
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

		const isWorkspaceValid = await checkIfWorkspaceIdIsValid(path, language);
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
		return NextResponse.next();
	}
}

export const config = {
	matcher: [
		'/',
		'/about',
		'/changelogs',
		'/support',
		'/auth/login',
		'/auth/register',
		'/auth/forgot-password',
		'/auth/reset-password',
		'/auth/verify-email',
		'/app',
		'/app/:workspaceId*',
	],
};
