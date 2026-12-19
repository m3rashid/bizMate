import { WorkspaceNotFound } from '@/components/lib/notFound';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/not-found')({
	component: WorkspaceNotFound,
	head: () => metadataToHead(createDefaultMeta('Not Found', 'The page you were looking for does not exist')),
});
