export type DiffEntry = { key: string; value: unknown };

// diffEntries turns the proposed "after" object of an action diff into the
// rows the approval UI renders. Non-objects have no rows.
export function diffEntries(after: unknown): DiffEntry[] {
	if (!after || typeof after !== 'object' || Array.isArray(after)) return [];
	return Object.entries(after as Record<string, unknown>).map(([key, value]) => ({ key, value }));
}

export function renderDiffValue(value: unknown): string {
	if (value === null || value === undefined) return '-';
	if (typeof value === 'object') return JSON.stringify(value);
	return String(value);
}
