import { createTranslationInstance, getCookieLanguage, SupportedLanguage } from './index';
import { PropsWithChildren, useEffect, useState } from 'react';
import { I18nextProvider } from 'react-i18next';

export function TranslationProvider(props: PropsWithChildren<{ language: SupportedLanguage }>) {
	const [i18n] = useState(() => createTranslationInstance(props.language));

	// The prerendered HTML is English; the cookie language is adopted on the client.
	// lang/dir are already corrected before paint by the inline script in __root.tsx.
	useEffect(() => {
		const cookieLanguage = getCookieLanguage(document.cookie);
		if (cookieLanguage && cookieLanguage !== i18n.resolvedLanguage) i18n.changeLanguage(cookieLanguage);
	}, [i18n]);

	return <I18nextProvider i18n={i18n}>{props.children}</I18nextProvider>;
}
