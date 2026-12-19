import { ProjectDetailView } from '@/components/apps/projects/projectDetail';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/projects/$projectId')({
	component: ProjectPage,
	head: () => metadataToHead(createDefaultMeta('Projects', 'Group tasks into projects and track them at a higher level')),
});

function ProjectPage() {
	const { workspaceId, projectId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId}>
			<ProjectDetailView workspaceId={workspaceId} projectId={projectId} />
		</PageContainer>
	);
}
