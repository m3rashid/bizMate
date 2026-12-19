import { ProjectsGrid } from '@/views/app/components/projectsGrid';
import { WorkspaceDashboard } from '@/views/app/components/workspaceDashboard';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/')({
	component: WorkspaceHome,
	head: () => metadataToHead(createDefaultMeta('Your Bizmate Workspace')),
});

function WorkspaceHome() {
	const { workspaceId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId}>
			<WorkspaceDashboard workspaceId={workspaceId} />
			<ProjectsGrid workspaceId={workspaceId} />
		</PageContainer>
	);
}
