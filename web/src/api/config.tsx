import { getCookieLanguage } from '@/translations/locale';
import { QueryClient } from '@tanstack/react-query';
import axios, { AxiosRequestConfig } from 'axios';

type OtherRequestOptions = {
	baseUrl?: string;
	downloadableContent?: { fileName: string };
};

export const baseUrl = process.env.NEXT_PUBLIC_BACKEND_API;

axios.interceptors.response.use(undefined, async (err) => {
	if (axios.isAxiosError(err) && err.response?.status === 401 && typeof window !== 'undefined') {
		const res = await fetch(baseUrl + '/auth/user', {
			credentials: 'include',
			headers: { 'Accept-Language': getCookieLanguage(document.cookie) ?? 'en' },
		});
		if (res.status === 401) {
			// keep the current page so the user lands back where they were
			const next = window.location.pathname + window.location.search;
			window.location.replace('/auth/login?next=' + encodeURIComponent(next));
		}
	}
	return Promise.reject(err);
});

export function getApiErrorMessage(err: unknown, fallback = 'Something went wrong, please try again') {
	if (axios.isAxiosError(err)) {
		const status = err.response?.status;
		const message = (err.response?.data as { message?: string })?.message;
		// a 401 can be a business answer (wrong password), not only an expired
		// session: prefer the server's message unless it is the default text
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
	// file downloads: ask axios for a blob and hand it to the browser instead
	// of returning parsed text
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
		// no caller consumes a download's return value; the union would break
		// every .data access on normal responses
		return res.data as ResponseType;
	}

	const res = await axios<ResponseType>({
		baseURL: otherOptions?.baseUrl ?? baseUrl,
		url: endpoint,
		withCredentials: true,
		...(requestOptions || {}),
		headers: {
			'Accept-Language': language,
			method: 'GET',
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
