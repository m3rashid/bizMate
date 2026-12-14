import { format } from 'date-fns';
import { enUS, hi, Locale } from 'date-fns/locale';

export type DateTimeFormatOptions = {
	time?: boolean;
	year?: boolean;
	locale?: Locale;
};

const urduMonths = ['جنوری', 'فروری', 'مارچ', 'اپریل', 'مئی', 'جون', 'جولائی', 'اگست', 'ستمبر', 'اکتوبر', 'نومبر', 'دسمبر'];
const urduDays = ['اتوار', 'پیر', 'منگل', 'بدھ', 'جمعرات', 'جمعہ', 'ہفتہ'];

// date-fns ships no Urdu locale: reuse the English one and localize the names
// the app actually formats (months, weekdays, day periods).
const urdu: Locale = {
	...enUS,
	code: 'ur',
	localize: {
		...enUS.localize,
		month: (index) => urduMonths[index] ?? '',
		day: (index) => urduDays[index] ?? '',
		dayPeriod: (period) => {
			if (period === 'am' || period === 'morning') return 'قبل دوپہر';
			if (period === 'pm' || period === 'afternoon' || period === 'evening') return 'بعد دوپہر';
			if (period === 'midnight') return 'آدھی رات';
			if (period === 'noon') return 'دوپہر';
			return 'رات';
		},
	},
};

// date-fns locale for the active UI language, so month and weekday names follow it
export function dateLocaleFor(language?: string): Locale {
	if (language?.startsWith('hi')) return hi;
	if (language?.startsWith('ur')) return urdu;
	return enUS;
}

// one display format for timestamps across the app: 10 Dec 2026, 05:28 PM
export function formatDateTime(value: Date | string | number, options?: DateTimeFormatOptions) {
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) return String(value);
	const pattern = `dd MMM${options?.year === false ? '' : ' yyyy'}${options?.time === false ? '' : ', hh:mm aa'}`;
	return format(date, pattern, { locale: options?.locale });
}
