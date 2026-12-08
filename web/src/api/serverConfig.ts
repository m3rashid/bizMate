import { apiClient } from './config';
import { isSupportedLanguage, languageCookie } from '@/translations/locale';
import { cookies } from 'next/headers';
import { AxiosRequestConfig } from 'axios';

export async function serverApiClient<ResponseType = any>(endpoint: string, requestOptions?: AxiosRequestConfig) {
	const cookieLanguage = (await cookies()).get(languageCookie)?.value;
	const language = isSupportedLanguage(cookieLanguage) ? cookieLanguage : 'en';
	return apiClient<ResponseType>(endpoint, {
		...requestOptions,
		headers: { 'Accept-Language': language, ...(requestOptions?.headers || {}) },
	});
}
