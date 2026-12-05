'use client';

import i18next, { getCookieLanguage, isSupportedLanguage, languageCookie, SupportedLanguage } from '@/translations';
import { useEffect, useState } from 'react';

export function LanguageSwitcher() {
	const [language, setLanguage] = useState<SupportedLanguage>('en');

	useEffect(() => {
		const syncLanguage = (nextLanguage: string) => {
			if (isSupportedLanguage(nextLanguage)) setLanguage(nextLanguage);
		};
		const savedLanguage = getCookieLanguage(document.cookie) ?? i18next.resolvedLanguage ?? i18next.language;
		syncLanguage(savedLanguage);
		document.documentElement.lang = savedLanguage;
		document.documentElement.dir = 'ltr';
		i18next.changeLanguage(savedLanguage);
		i18next.on('languageChanged', syncLanguage);
		return () => {
			i18next.off('languageChanged', syncLanguage);
		};
	}, []);

	return (
		<select
			aria-label='Language'
			className='rounded-md border border-gray-300 bg-white px-2 py-1 text-sm'
			value={language}
			onChange={(event) => {
				const nextLanguage = event.target.value;
				if (!isSupportedLanguage(nextLanguage)) return;
				document.cookie = `${languageCookie}=${nextLanguage}; Path=/; Max-Age=31536000; SameSite=Lax`;
				i18next.changeLanguage(nextLanguage);
			}}
		>
			<option value='en'>English</option>
			<option value='hi'>हिन्दी</option>
		</select>
	);
}
