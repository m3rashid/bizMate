const HEX_PATTERN = /^#?([0-9a-f]{3}|[0-9a-f]{6})$/i;

/** Expands shorthand hex (#abc) and lowercases; returns fallback when value is not a hex color. */
export function normalizeHex(value: string, fallback = '#000000'): string {
	const match = HEX_PATTERN.exec(value.trim());
	if (!match) return fallback;
	const hex = match[1].toLowerCase();
	return '#' + (hex.length === 3 ? hex.replace(/./g, '$&$&') : hex);
}
