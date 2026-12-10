'use client';

import { enUS, hi, Locale } from 'date-fns/locale';
import { useTranslation } from 'react-i18next';

// date-fns locale for the active UI language, so weekdays and months follow it
export function useDateLocale(): Locale {
	const { i18n } = useTranslation();
	return i18n.language?.startsWith('hi') ? hi : enUS;
}
