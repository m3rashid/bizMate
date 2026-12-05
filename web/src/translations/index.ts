import english from './english.json';
import hindi from './hindi.json';
import { isSupportedLanguage } from './locale';
import i18next from 'i18next';
import { initReactI18next } from 'react-i18next';

export { getCookieLanguage, isSupportedLanguage, languageCookie, supportedLanguages } from './locale';
export type { SupportedLanguage } from './locale';

i18next.on('languageChanged', (language) => {
	if (typeof document !== 'undefined' && isSupportedLanguage(language)) {
		document.documentElement.lang = language;
		document.documentElement.dir = 'ltr';
	}
});

i18next.use(initReactI18next).init({
	lng: 'en',
	fallbackLng: 'en',
	resources: {
		en: { translation: english },
		hi: { translation: hindi },
	},
});

export default i18next;
