import { ListProjects } from '@/components/apps/projects/listProjects';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/projects/')({
	component: ProjectsPage,
	head: () => metadataToHead(createDefaultMeta('Projects', 'Group tasks into projects and track them at a higher level')),
});

function ProjectsPage() {
	const { workspaceId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId}>
			<ListProjects workspaceId={workspaceId} />
		</PageContainer>
	);
}
