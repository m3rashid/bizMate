import { FormNav } from '@/components/apps/forms/formNav';
import { FormResponsesTable } from '@/components/apps/forms/designer/formResponse';
import { PageNotFound } from '@/components/lib/notFound';
import { PermissionGate } from '@/components/lib/permissionGate';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { PERMISSION_READ } from '@/utils/constants';
import { createDefaultMeta, isObjectId, isUuid } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/forms/$formId/responses')({
	validateSearch: (search: Record<string, unknown>) => ({
		response: typeof search.response === 'string' ? search.response : undefined,
	}),
	component: FormResponses,
	head: () => metadataToHead(createDefaultMeta('Form Responses', 'Read and review submitted responses')),
});

function FormResponses() {
	const { workspaceId, formId } = Route.useParams();
	const { response } = Route.useSearch();
	if (!isUuid(formId)) return <PageNotFound />;

	const initialResponseId = isUuid(response ?? '') || isObjectId(response) ? response : undefined;

	return (
		<PageContainer workspaceId={workspaceId}>
			<FormNav workspaceId={workspaceId} formId={formId} active='responses' className='mb-4' />
			<PermissionGate objectType='form_responses' level={PERMISSION_READ}>
				<FormResponsesTable formId={formId} workspaceId={workspaceId} initialResponseId={initialResponseId} />
			</PermissionGate>
		</PageContainer>
	);
}
