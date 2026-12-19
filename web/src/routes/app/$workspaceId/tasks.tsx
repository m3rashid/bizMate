import { ListTasks } from '@/components/apps/tasks/listTasks';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/tasks')({
	component: TasksPage,
	head: () => metadataToHead(createDefaultMeta('Tasks', 'Plan, track and finish the work of your team')),
});

function TasksPage() {
	const { workspaceId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId}>
			<ListTasks workspaceId={workspaceId} />
		</PageContainer>
	);
}
