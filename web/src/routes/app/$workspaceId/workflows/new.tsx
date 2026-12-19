import { WorkflowEditor } from '@/components/apps/workflows/editor';
import { PermissionGate } from '@/components/lib/permissionGate';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { PERMISSION_CREATE } from '@/utils/constants';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/workflows/new')({
	validateSearch: (search: Record<string, unknown>) => ({
		template: typeof search.template === 'string' ? search.template : undefined,
	}),
	component: NewWorkflow,
	head: () => metadataToHead(createDefaultMeta('New workflow', 'Create a workflow')),
});

function NewWorkflow() {
	const { workspaceId } = Route.useParams();
	const { template } = Route.useSearch();

	return (
		<PageContainer workspaceId={workspaceId}>
			<PermissionGate objectType='workflow' level={PERMISSION_CREATE}>
				<WorkflowEditor workspaceId={workspaceId} templateId={template} />
			</PermissionGate>
		</PageContainer>
	);
}
