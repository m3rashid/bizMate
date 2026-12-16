import { WorkspaceNotFound } from '@/components/lib/notFound';
import { createDefaultMeta } from '@/utils/helpers';
import { Metadata } from 'next';

export default function WorkspaceNotFoundPage() {
	return <WorkspaceNotFound />;
}

export const metadata: Metadata = createDefaultMeta('Not Found', 'The page you were looking for does not exist');
