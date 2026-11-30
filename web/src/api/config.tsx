import { QueryClient } from '@tanstack/react-query';
import axios, { AxiosRequestConfig } from 'axios';

type OtherRequestOptions = {
	baseUrl?: string;
	downloadableContent?: { fileName: string };
};

export const baseUrl = process.env.NEXT_PUBLIC_BACKEND_API;

axios.interceptors.response.use(undefined, async (err) => {
	if (axios.isAxiosError(err) && err.response?.status === 401 && typeof window !== 'undefined') {
		const res = await fetch(baseUrl + '/auth/user', { credentials: 'include' });
		if (res.status === 401) window.location.replace('/auth/login');
	}
	return Promise.reject(err);
});

export function getApiErrorMessage(err: unknown, fallback = 'Something went wrong, please try again') {
	if (axios.isAxiosError(err)) {
		const message = (err.response?.data as { message?: string })?.message;
		if (message) return message;
	}
	return fallback;
}

export async function apiClient<ResponseType = any>(endpoint: string, requestOptions?: AxiosRequestConfig, otherOptions?: OtherRequestOptions) {
	const res = await axios<ResponseType>({
		baseURL: otherOptions?.baseUrl ?? baseUrl,
		url: endpoint,
		withCredentials: true,
		...(requestOptions || {}),
		headers: {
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
