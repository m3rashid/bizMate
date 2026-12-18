import { getCookieLanguage } from '@/translations/locale';
import { isPublicFormPath } from '@/utils/authRedirect';
import { QueryClient } from '@tanstack/react-query';
import axios, { AxiosRequestConfig } from 'axios';

type OtherRequestOptions = {
	baseUrl?: string;
	downloadableContent?: { fileName: string };
};

export const baseUrl = import.meta.env.VITE_BACKEND_API;

// one probe shared by concurrent 401s: avoids a burst of /auth/user calls and redirects
let sessionProbe: Promise<boolean> | null = null;

// The mounted router registers a client-side redirect; a plain document navigation (the
// fallback before mount) aborts whatever navigation the browser is already doing.
let unauthorizedHandler: ((next: string) => void) | null = null;

export function setUnauthorizedHandler(handler: ((next: string) => void) | null) {
	unauthorizedHandler = handler;
	return () => {
		if (unauthorizedHandler === handler) unauthorizedHandler = null;
	};
}

function sessionIsAlive(): Promise<boolean> {
	if (!sessionProbe) {
		sessionProbe = fetch(baseUrl + '/auth/user', {
			credentials: 'include',
			headers: { 'Accept-Language': typeof document === 'undefined' ? 'en' : (getCookieLanguage(document.cookie) ?? 'en') },
		})
			.then((res) => res.status !== 401)
			// a network error is not a dead session: never log the user out for it
			.catch(() => true)
			.finally(() => {
				sessionProbe = null;
			});
	}
	return sessionProbe;
}

axios.interceptors.response.use(undefined, async (err) => {
	if (axios.isAxiosError(err) && err.response?.status === 401 && typeof window !== 'undefined') {
		const path = window.location.pathname;
		const url = err.config?.url ?? '';
		// a 401 is often a business answer (wrong password, 2FA, anonymous form): only a dead session in /app redirects
		const isAuthAttempt = /\/auth\/(login|register|forgot-password|reset-password|verify-email|resend-verification|invites\/respond)/.test(url);
		// the public form-fill page allows anonymous visitors: its 401s must not bounce to login
		if (path.startsWith('/app') && !isPublicFormPath(path) && !isAuthAttempt && !(await sessionIsAlive())) {
			// keep the current page so the user lands back where they were
			const next = path + window.location.search;
			if (unauthorizedHandler) unauthorizedHandler(next);
			else window.location.replace('/auth/login?next=' + encodeURIComponent(next));
		}
	}
	return Promise.reject(err);
});

export function getApiErrorMessage(err: unknown, fallback = 'Something went wrong, please try again') {
	if (axios.isAxiosError(err)) {
		const status = err.response?.status;
		const message = (err.response?.data as { message?: string })?.message;
		// a 401 can be a business answer (wrong password): prefer the server's message unless it is the default text
		if (status === 401) {
			return message && message !== 'Unauthorized' ? message : 'Your session has expired, please log in again';
		}
		if (status === 403) return "You don't have permission to do this";
		if (message) return message;
	}
	return fallback;
}

export async function apiClient<ResponseType = any>(endpoint: string, requestOptions?: AxiosRequestConfig, otherOptions?: OtherRequestOptions) {
	const language = typeof document === 'undefined' ? 'en' : (getCookieLanguage(document.cookie) ?? 'en');
	// downloads: fetch a blob and hand it to the browser instead of returning parsed text
	if (otherOptions?.downloadableContent) {
		const res = await axios<Blob>({
			baseURL: otherOptions?.baseUrl ?? baseUrl,
			url: endpoint,
			withCredentials: true,
			responseType: 'blob',
			...(requestOptions || {}),
			headers: {
				'Accept-Language': language,
				...(requestOptions?.headers || {}),
			},
		});

		const url = window.URL.createObjectURL(res.data);
		const link = document.createElement('a');
		link.href = url;
		link.download = otherOptions.downloadableContent.fileName;
		document.body.appendChild(link);
		link.click();
		link.remove();
		window.URL.revokeObjectURL(url);
		// no caller consumes a download's return value; a union return would break .data on normal responses
		return res.data as ResponseType;
	}

	const res = await axios<ResponseType>({
		baseURL: otherOptions?.baseUrl ?? baseUrl,
		url: endpoint,
		method: requestOptions?.method ?? 'GET',
		withCredentials: true,
		...(requestOptions || {}),
		headers: {
			'Accept-Language': language,
			'Content-Type': 'application/json',
			...(requestOptions?.headers || {}),
		},
	});
	return res.data;
}

export function getQueryClientForServer() {
	return new QueryClient({
		defaultOptions: {
			queries: {
				staleTime: 60 * 1000,
			},
		},
	});
}
