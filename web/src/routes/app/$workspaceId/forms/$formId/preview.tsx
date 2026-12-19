import { FormNav } from '@/components/apps/forms/formNav';
import { PreviewForm } from '@/components/apps/forms/designer/previewForm';
import { PageNotFound } from '@/components/lib/notFound';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/forms/$formId/preview')({
	component: FormPreview,
	head: () => metadataToHead(createDefaultMeta('Preview form')),
});

function FormPreview() {
	const { workspaceId, formId } = Route.useParams();
	if (!isUuid(formId)) return <PageNotFound />;

	return (
		<PageContainer workspaceId={workspaceId} bodyClassName='flex flex-col items-center gap-4'>
			<FormNav workspaceId={workspaceId} formId={formId} active='preview' className='max-w-[650px] min-w-80' />
			<PreviewForm formId={formId} workspaceId={workspaceId} />
		</PageContainer>
	);
}
