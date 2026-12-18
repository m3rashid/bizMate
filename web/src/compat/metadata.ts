// shortcut: Next's Metadata type kept only while routes migrate to TanStack head config.
export type Metadata = {
	title?: string;
	description?: string;
	robots?: string;
	[key: string]: unknown;
};

export function metadataToHead(metadata: Metadata) {
	const meta: Array<Record<string, string>> = [];
	if (metadata.title) meta.push({ title: String(metadata.title) });
	if (metadata.description) meta.push({ name: 'description', content: metadata.description });
	if (metadata.robots) meta.push({ name: 'robots', content: String(metadata.robots) });
	return { meta };
}
