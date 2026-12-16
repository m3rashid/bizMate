// The event builder edits only frequency, interval and end date of an iCal
// RRULE; everything else (BYDAY, WKST, COUNT, ...) is kept from the stored rule
// so a rename never silently changes when the event happens.
const editedParts = /^(FREQ|INTERVAL|UNTIL)=/;

export function parseRepeatRule(rule: string): { frequency: string; interval: string; until: string } {
	const frequency = (rule.match(/FREQ=([A-Z]+)/)?.[1] || '').toUpperCase();
	const interval = rule.match(/INTERVAL=(\d+)/)?.[1] || '1';
	const untilMatch = rule.match(/UNTIL=(\d{4})(\d{2})(\d{2})/);
	return { frequency, interval, until: untilMatch ? `${untilMatch[1]}-${untilMatch[2]}-${untilMatch[3]}` : '' };
}

export function buildRepeatRule(frequency: string, interval: string, until: string, originalRule = ''): string {
	if (!frequency) return '';

	const parts = [`FREQ=${frequency}`];
	for (const part of originalRule.split(';')) {
		// COUNT and UNTIL are mutually exclusive: an explicit end date wins
		if (!part || editedParts.test(part)) continue;
		if (until && part.startsWith('COUNT=')) continue;
		parts.push(part);
	}

	const every = Number(interval);
	if (every > 1) parts.push(`INTERVAL=${every}`);
	if (until) parts.push(`UNTIL=${until.replace(/-/g, '')}T235959Z`);
	return parts.join(';');
}
