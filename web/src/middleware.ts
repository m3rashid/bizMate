import { isSupportedLanguage } from './translations/locale';
import { isUuid, sessionTokenExpired } from './utils/helpers';
import { NextResponse } from 'next/server';
import type { NextRequest } from 'next/server';

// fetch-based (Edge-runtime safe; axios must stay out of middleware)
function localeHeader(request: NextRequest) {
	const language = request.cookies.get('bizmate-locale')?.value;
	return isSupportedLanguage(language) ? language : 'en';
}

// Public form fill pages have no session, so the workspace is checked directly.
async function checkWorkspaceExists(workspaceId: string, language: string) {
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
		const res = await checkWorkspaceExists(workspaceId, language);
		return !!res;
	}
}

type SessionCheck = {
	// null means the backend rejected the session (or was unreachable)
	workspaceIds: string[] | null;
	// set when the backend wants the stale token cookie deleted
	staleCookie: string | null;
};

// One backend call answers both questions: is the session valid, and which
// workspaces may it open. /auth/workspaces is the authenticated list it needs.
async function checkSession(sessionCookie: string, language: string): Promise<SessionCheck> {
	try {
		const res = await fetch(`${process.env.NEXT_PUBLIC_BACKEND_API}/auth/workspaces`, {
			headers: { Authorization: sessionCookie, 'Accept-Language': language },
		});

		if (!res.ok) return { workspaceIds: null, staleCookie: res.headers.get('set-cookie') || '' };

		const body = await res.json();
		const list = Array.isArray(body?.data) ? body.data : [];
		return { workspaceIds: list.map((workspace: { id: string }) => workspace.id), staleCookie: null };
	} catch {
		return { workspaceIds: null, staleCookie: '' };
	}
}

function workspaceIdFromPath(path: string) {
	const pathParams = path.split('/app')[1];
	if (!pathParams) return null;
	const workspaceId = pathParams.split('/')[1];
	if (!workspaceId || workspaceId === 'account') return null;
	return workspaceId;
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

		const { workspaceIds, staleCookie } = await checkSession(sessionCookie, language);

		if (loggedOutPaths.includes(path)) {
			// recovery links must open with or without a session; only entry pages bounce to the app
			if (!recoveryPaths.includes(path) && staleCookie === null) return NextResponse.redirect(new URL(nextAppPath(request) ?? '/app', request.url));
			const res = NextResponse.next();
			if (staleCookie) res.headers.set('set-cookie', staleCookie);
			return res;
		}

		if (staleCookie !== null) {
			const loginUrl = new URL('/auth/login', request.url);
			loginUrl.searchParams.set('next', path + request.nextUrl.search);
			const res = NextResponse.redirect(loginUrl);
			if (staleCookie) res.headers.set('set-cookie', staleCookie);
			return res;
		}

		const workspaceId = workspaceIdFromPath(path);
		if (workspaceId && !workspaceIds?.includes(workspaceId)) {
			return NextResponse.rewrite(new URL('/app/not-found', request.url));
		}
		return NextResponse.next();
	} else {
		if (!publicPaths.includes(path)) {
			if (loggedOutPaths.includes(path)) {
				const res = NextResponse.next();
				request.cookies.delete('token');
				res.cookies.delete('token');
				return res;
			}
			const loginUrl = new URL('/auth/login', request.url);
			loginUrl.searchParams.set('next', path + request.nextUrl.search);
			const redirect = NextResponse.redirect(loginUrl);
			// the browser keeps its copy otherwise: deleting it on the request only
			// hides it from this middleware pass
			redirect.cookies.delete('token');
			return redirect;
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
		'/oauth/:path*',
		'/app',
		'/app/:workspaceId*',
	],
};
