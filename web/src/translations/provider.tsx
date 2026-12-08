'use client';

import { createTranslationInstance, SupportedLanguage } from './index';
import { PropsWithChildren, useState } from 'react';
import { I18nextProvider } from 'react-i18next';

export function TranslationProvider(props: PropsWithChildren<{ language: SupportedLanguage }>) {
	const [i18n] = useState(() => createTranslationInstance(props.language));
	return <I18nextProvider i18n={i18n}>{props.children}</I18nextProvider>;
}
