// Only same-origin /app paths may be followed after login (ported from the Next middleware).
export function safeNextAppPath(next: string | null | undefined, origin: string): string | null {
	if (!next || !next.startsWith('/app')) return null;
	try {
		const url = new URL(next, origin);
		if (url.origin !== origin) return null;
		if (url.pathname !== '/app' && !url.pathname.startsWith('/app/')) return null;
		return url.pathname + url.search;
	} catch {
		return null;
	}
}

export function loginHref(currentHref: string) {
	return `/auth/login?next=${encodeURIComponent(currentHref)}`;
}

// /app/{workspaceId}/forms/{formId} is the public form-fill page: no session may be required,
// and a 401 there must never bounce an anonymous filler to login.
export const publicFormPathPattern = /^\/app\/[^/]+\/forms\/[^/]+$/;

export function isPublicFormPath(pathname: string) {
	return publicFormPathPattern.test(pathname);
}
