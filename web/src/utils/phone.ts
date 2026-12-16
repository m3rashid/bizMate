// splitPhoneValue separates a stored phone value into country extension and
// number. Only a known extension prefix is stripped: a plain split(' ') would
// cut "+91 98765 43210" down to "98765" and turn "9876543210" into an
// "undefined" number.
export function splitPhoneValue(value: string, extensions: string[], fallbackExt: string): { ext: string; number: string } {
	const trimmed = value.trim();
	if (!trimmed) return { ext: fallbackExt, number: '' };
	const ext = extensions.find((candidate) => trimmed === candidate || trimmed.startsWith(candidate + ' '));
	if (!ext) return { ext: fallbackExt, number: trimmed };
	return { ext, number: trimmed.slice(ext.length).trim() };
}

// joinPhoneValue leaves the submitted value empty when no number was typed, so
// an untouched form does not submit a bare "+91 ".
export function joinPhoneValue(number: string, ext: string): string {
	const trimmed = number.trim();
	return trimmed ? ext + ' ' + trimmed : '';
}
