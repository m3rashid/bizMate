import { useCurrentUser } from '@/api/session';
import { FormFillup } from '@/components/apps/forms/designer/fillForm';
import { PageNotFound } from '@/components/lib/notFound';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

// public: reachable without a session (the guards exempt this exact path)
export const Route = createFileRoute('/app/$workspaceId/forms/$formId/')({
	component: FillForm,
	head: () => metadataToHead(createDefaultMeta('Fill form')),
});

function FillForm() {
	const { workspaceId, formId } = Route.useParams();
	const { data } = useCurrentUser();

	if (!isUuid(formId)) return <PageNotFound />;

	return (
		<div className='flex justify-center p-4'>
			<FormFillup formId={formId} workspaceId={workspaceId} loggedIn={!!data?.data} />
		</div>
	);
}
