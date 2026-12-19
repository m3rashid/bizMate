import { ListForms } from '@/components/apps/forms/listTable';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/forms/')({
	component: FormsPage,
	head: () => metadataToHead(createDefaultMeta('Forms', 'Manage your forms')),
});

function FormsPage() {
	const { workspaceId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId}>
			<ListForms workspaceId={workspaceId} />
		</PageContainer>
	);
}
