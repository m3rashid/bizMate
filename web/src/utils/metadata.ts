// PageMetadata is a loose page-head shape; routes convert it with metadataToHead.
export type PageMetadata = {
	title?: string;
	description?: string;
	robots?: string;
	[key: string]: unknown;
};

export function metadataToHead(metadata: PageMetadata) {
	const meta: Array<Record<string, string>> = [];
	if (metadata.title) meta.push({ title: String(metadata.title) });
	if (metadata.description) meta.push({ name: 'description', content: metadata.description });
	if (metadata.robots) meta.push({ name: 'robots', content: String(metadata.robots) });
	return { meta };
}
