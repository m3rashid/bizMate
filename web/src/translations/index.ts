import english from './english.json';
import hindi from './hindi.json';
import urdu from './urdu.json';
import { getLocaleDirection, isSupportedLanguage } from './locale';
import type { SupportedLanguage } from './locale';
import i18next, { createInstance } from 'i18next';
import { initReactI18next } from 'react-i18next';

export { getCookieLanguage, getLocaleDirection, isSupportedLanguage, languageCookie, localeDirections, supportedLanguages } from './locale';
export type { SupportedLanguage, TextDirection } from './locale';

export const resources = {
	en: { translation: english },
	hi: { translation: hindi },
	ur: { translation: urdu },
};

export function createTranslationInstance(language: SupportedLanguage) {
	const instance = createInstance();
	instance.use(initReactI18next).init({
		lng: language,
		fallbackLng: false,
		resources,
		initImmediate: false,
	});
	instance.on('languageChanged', (nextLanguage) => {
		if (typeof document !== 'undefined' && isSupportedLanguage(nextLanguage)) {
			document.documentElement.lang = nextLanguage;
			document.documentElement.dir = getLocaleDirection(nextLanguage);
		}
	});
	return instance;
}

// Keep the default English instance for consumers rendered outside the app provider.
i18next.use(initReactI18next).init({ lng: 'en', fallbackLng: false, resources });

export default i18next;
