'use client';

import { useTranslation } from 'react-i18next';

export function TranslatedText(props: { text: string }) {
	const { t } = useTranslation();
	return t(props.text);
}
