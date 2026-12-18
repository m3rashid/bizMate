export type DiffEntry = { key: string; value: unknown };

// turns the proposed "after" object of an action diff into approval-UI rows; non-objects have none
export function diffEntries(after: unknown): DiffEntry[] {
	if (!after || typeof after !== 'object' || Array.isArray(after)) return [];
	return Object.entries(after as Record<string, unknown>).map(([key, value]) => ({ key, value }));
}

// field keys are JSON names (form_body, project_id): show them as words, keeping the ID suffix recognizable
export function humanizeKey(key: string): string {
	return key
		.split('_')
		.filter(Boolean)
		.map((word, index) => (word === 'id' ? 'ID' : index === 0 ? word.charAt(0).toUpperCase() + word.slice(1) : word))
		.join(' ');
}
