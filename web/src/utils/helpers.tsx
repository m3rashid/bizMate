import { type ClassValue, clsx } from 'clsx';
import { PageMetadata } from '@/utils/metadata';
import { twMerge } from 'tailwind-merge';

export function cn(...inputs: ClassValue[]) {
	return twMerge(clsx(inputs));
}

const SAFE_LINK_SCHEMES = ['http:', 'https:', 'mailto:', 'tel:'];

// safeHref: only app-relative paths and known schemes pass; javascript:/data: links render without an href
export function safeHref(href?: string | null): string | undefined {
	if (!href) return undefined;
	const trimmed = href.trim();
	if (!trimmed) return undefined;
	if (trimmed.startsWith('/') && !trimmed.startsWith('//')) return trimmed;
	try {
		const url = new URL(trimmed);
		return SAFE_LINK_SCHEMES.includes(url.protocol) ? trimmed : undefined;
	} catch {
		return undefined;
	}
}

export function generateRandomString(len = 10) {
	return Math.random()
		.toString(36)
		.substring(2, len + 2);
}

export function toSentenceCase(str: string | string[]) {
	if (typeof str === 'string') return str.charAt(0).toUpperCase() + str.slice(1);
	return str.map((s) => s.charAt(0).toUpperCase() + s.slice(1)).join(' ');
}

export function camelCaseToSentenceCase(str: string) {
	const result = str.replace(/([A-Z])/g, ' $1');
	return toSentenceCase(result);
}

export function snakeCaseToSentenceCase(str: string) {
	const result = str.replace(/_/g, ' ');
	return toSentenceCase(result);
}

export function getUniqueObjectsByKey<T extends Record<string, any>>(arr: Array<T>, key: string) {
	const keyMap = new Map<string, boolean>();
	return arr.filter((obj) => {
		if (keyMap.has(obj[key])) return false;
		keyMap.set(obj[key], true);
		return true;
	});
}

export function safeJsonParse(content: string, defaultReturn: any, validations?: (res: any) => boolean) {
	try {
		const res = JSON.parse(content);
		if (validations && !validations(res)) throw new Error('Validations failed');
		return res;
	} catch {
		return defaultReturn;
	}
}

export function safeParseNumber(num: string | undefined, defaultReturn: number) {
	try {
		if (!num) return defaultReturn;
		const res = parseInt(num, 10);
		if (isNaN(res)) throw new Error('NaN');
		return res;
	} catch {
		return defaultReturn;
	}
}

export function shuffleArray(arr: Array<any>) {
	const newArr = [...arr];
	return newArr.sort(() => Math.random() - 0.5);
}

export function isUuid(id: string) {
	const regex = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;
	return regex.test(id);
}

export function isObjectId(id?: string) {
	return !!id && /^[0-9a-fA-F]{24}$/.test(id);
}

export function getTailwindColor(name: string) {
	// theme colors live in globals.css @theme; resolve at runtime in the browser
	return `var(--color-${name})`;
}

export function tokenTimeToDate(tokenTime: number) {
	const date = new Date(0);
	date.setUTCSeconds(tokenTime);
	return date;
}

// decodeBase64Url decodes a JWT part: it is base64url, which atob rejects.
export function decodeBase64Url(value: string) {
	const base64 = value.replace(/-/g, '+').replace(/_/g, '/');
	return atob(base64.padEnd(base64.length + ((4 - (base64.length % 4)) % 4), '='));
}

export function sessionTokenExpired(sessionCookie: string) {
	try {
		const token = sessionCookie.split('Bearer ')[1];
		const tokenPayload = token.split('.')[1];
		const payload = JSON.parse(decodeBase64Url(tokenPayload));
		const tokenTime = tokenTimeToDate(payload.exp);
		const currentTime = new Date();
		return currentTime > tokenTime;
	} catch {
		return true;
	}
}

export function createDefaultMeta(_title: string, _description?: string): PageMetadata {
	const title = `${_title} - Bizmate`;
	const description = _description || 'Manage your organization with confidence';
	return {
		title,
		description,
		robots: 'index, follow',
	};
}

export function activateOnKey(onActivate: () => void) {
	return (e: React.KeyboardEvent<HTMLElement>) => {
		if (e.key === 'Enter' || e.key === ' ') {
			e.preventDefault();
			onActivate();
		}
	};
}

export function describeUserAgent(userAgent?: string | null): string {
	if (!userAgent) return '';
	const browser = /Edg\//.test(userAgent)
		? 'Edge'
		: /OPR\//.test(userAgent)
			? 'Opera'
			: /Firefox\//.test(userAgent)
				? 'Firefox'
				: /Chrome\//.test(userAgent)
					? 'Chrome'
					: /Safari\//.test(userAgent)
						? 'Safari'
						: '';
	const os = /Windows/.test(userAgent)
		? 'Windows'
		: /Android/.test(userAgent)
			? 'Android'
			: /iPhone|iPad/.test(userAgent)
				? 'iOS'
				: /Macintosh|Mac OS X/.test(userAgent)
					? 'macOS'
					: /Linux/.test(userAgent)
						? 'Linux'
						: '';
	if (browser && os) return `${browser} on ${os}`;
	return browser || os || userAgent.slice(0, 60);
}

// searchParamsFromSearch turns TanStack's parsed search object into the URLSearchParams UI code expects.
export function searchParamsFromSearch(search: Record<string, unknown>): URLSearchParams {
	const params = new URLSearchParams();
	for (const [key, value] of Object.entries(search)) {
		for (const item of Array.isArray(value) ? value : [value]) {
			if (item !== undefined && item !== null) params.append(key, String(item));
		}
	}
	return params;
}
