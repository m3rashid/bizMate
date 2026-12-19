import { HrTabs } from '@/views/app/[workspaceId]/hr/components/hrTabs';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/hr/')({
	component: HumanResources,
	head: () => metadataToHead(createDefaultMeta('Human Resources', 'Manage members, roles and invitations')),
});

function HumanResources() {
	const { workspaceId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId}>
			<HrTabs workspaceId={workspaceId} />
		</PageContainer>
	);
}
