import { WorkflowEditor } from '@/components/apps/workflows/editor';
import { PageNotFound } from '@/components/lib/notFound';
import { PermissionGate } from '@/components/lib/permissionGate';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/workflows/$workflowId')({
	component: EditWorkflow,
	head: () => metadataToHead(createDefaultMeta('Edit workflow', 'Edit a workflow')),
});

function EditWorkflow() {
	const { workspaceId, workflowId } = Route.useParams();
	if (!isUuid(workflowId)) return <PageNotFound />;

	return (
		<PageContainer workspaceId={workspaceId}>
			<PermissionGate objectType='workflow' level={PERMISSION_UPDATE}>
				<WorkflowEditor workspaceId={workspaceId} workflowId={workflowId} />
			</PermissionGate>
		</PageContainer>
	);
}
