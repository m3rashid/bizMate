'use client';

import { formatDateTime, DateTimeFormatOptions } from '@/utils/date';
import { enUS, hi, Locale } from 'date-fns/locale';
import { useTranslation } from 'react-i18next';

// date-fns locale for the active UI language, so weekdays and months follow it
export function useDateLocale(): Locale {
	const { i18n } = useTranslation();
	// date-fns ships no Urdu locale; Urdu dates fall back to English formatting
	return i18n.language?.startsWith('hi') ? hi : enUS;
}

// the shared timestamp format bound to the active UI language
export function useFormatDateTime() {
	const locale = useDateLocale();
	return (value: Date | string | number, options?: Omit<DateTimeFormatOptions, 'locale'>) => formatDateTime(value, { ...options, locale });
}
