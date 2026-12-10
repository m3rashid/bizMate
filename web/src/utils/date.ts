import { format } from 'date-fns';
import { Locale } from 'date-fns/locale';

export type DateTimeFormatOptions = {
	time?: boolean;
	year?: boolean;
	locale?: Locale;
};

// one display format for timestamps across the app: 10 Dec 2026, 05:28 PM
export function formatDateTime(value: Date | string | number, options?: DateTimeFormatOptions) {
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) return String(value);
	const pattern = `dd MMM${options?.year === false ? '' : ' yyyy'}${options?.time === false ? '' : ', hh:mm aa'}`;
	return format(date, pattern, { locale: options?.locale });
}
