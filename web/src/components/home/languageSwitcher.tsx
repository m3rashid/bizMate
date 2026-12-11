'use client';

import { getCookieLanguage, getLocaleDirection, isSupportedLanguage, languageCookie, SupportedLanguage } from '@/translations';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

export function LanguageSwitcher() {
	const { i18n, t } = useTranslation();
	const [language, setLanguage] = useState<SupportedLanguage>(
		isSupportedLanguage(i18n.resolvedLanguage) ? i18n.resolvedLanguage : isSupportedLanguage(i18n.language) ? i18n.language : 'en'
	);

	useEffect(() => {
		const syncLanguage = (nextLanguage: string) => {
			if (isSupportedLanguage(nextLanguage)) setLanguage(nextLanguage);
		};
		const savedLanguage = getCookieLanguage(document.cookie) ?? i18n.resolvedLanguage ?? i18n.language;
		syncLanguage(savedLanguage);
		document.documentElement.lang = savedLanguage;
		document.documentElement.dir = getLocaleDirection(savedLanguage);
		i18n.changeLanguage(savedLanguage);
		i18n.on('languageChanged', syncLanguage);
		return () => {
			i18n.off('languageChanged', syncLanguage);
		};
	}, [i18n]);

	return (
		<select
			aria-label={t('Language')}
			className='rounded-md border border-gray-300 bg-white px-2 py-1 text-sm'
			value={language}
			onChange={(event) => {
				const nextLanguage = event.target.value;
				if (!isSupportedLanguage(nextLanguage)) return;
				document.cookie = `${languageCookie}=${nextLanguage}; Path=/; Max-Age=31536000; SameSite=Lax`;
				i18n.changeLanguage(nextLanguage);
			}}
		>
			<option value='en'>English</option>
			<option value='hi'>हिन्दी</option>
			<option value='ur'>اردو</option>
		</select>
	);
}
