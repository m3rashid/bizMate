// splits a phone value into country extension and number; strip only a known extension prefix so plain numbers survive
export function splitPhoneValue(value: string, extensions: string[], fallbackExt: string): { ext: string; number: string } {
	const trimmed = value.trim();
	if (!trimmed) return { ext: fallbackExt, number: '' };
	const ext = extensions.find((candidate) => trimmed === candidate || trimmed.startsWith(candidate + ' '));
	if (!ext) return { ext: fallbackExt, number: trimmed };
	return { ext, number: trimmed.slice(ext.length).trim() };
}

// leaves the value empty when no number was typed, so an untouched form does not submit a bare "+91 "
export function joinPhoneValue(number: string, ext: string): string {
	const trimmed = number.trim();
	return trimmed ? ext + ' ' + trimmed : '';
}
