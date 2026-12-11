export const supportedLanguages = ['en', 'hi', 'ur'] as const;
export type SupportedLanguage = (typeof supportedLanguages)[number];
export type TextDirection = 'ltr' | 'rtl';
export const localeDirections: Record<string, TextDirection> = {
	en: 'ltr',
	hi: 'ltr',
	ur: 'rtl',
	ar: 'rtl', // Direction-only fixture; Arabic translations are not included.
};
export const languageCookie = 'bizmate-locale';

export function getLocaleDirection(language: string): TextDirection {
	return Object.prototype.hasOwnProperty.call(localeDirections, language) ? localeDirections[language] : 'ltr';
}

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
