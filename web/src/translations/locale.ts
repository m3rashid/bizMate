export const supportedLanguages = ['en', 'hi'] as const;
export type SupportedLanguage = (typeof supportedLanguages)[number];
export const languageCookie = 'bizmate-locale';

export function isSupportedLanguage(language: string | undefined): language is SupportedLanguage {
	return supportedLanguages.includes(language as SupportedLanguage);
}

export function getCookieLanguage(cookie: string | undefined): SupportedLanguage | undefined {
	const language = cookie
		?.split(';')
		.map((value) => value.trim())
		.find((value) => value.startsWith(`${languageCookie}=`))
		?.split('=')[1];
	return isSupportedLanguage(language) ? language : undefined;
}
