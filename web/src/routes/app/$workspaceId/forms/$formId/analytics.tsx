import { AnalyticsList } from '@/views/app/[workspaceId]/forms/[formId]/analytics/components/analyticsList';
import { FormNav } from '@/components/apps/forms/formNav';
import { PageNotFound } from '@/components/lib/notFound';
import { PermissionGate } from '@/components/lib/permissionGate';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { PERMISSION_READ } from '@/utils/constants';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/forms/$formId/analytics')({
	component: FormAnalytics,
	head: () => metadataToHead(createDefaultMeta('Form Analytics', 'See how your form is doing')),
});

function FormAnalytics() {
	const { workspaceId, formId } = Route.useParams();
	if (!isUuid(formId)) return <PageNotFound />;

	return (
		<PageContainer workspaceId={workspaceId}>
			<FormNav workspaceId={workspaceId} formId={formId} active='analytics' className='mb-4' />
			<PermissionGate objectType='form_analysis' level={PERMISSION_READ}>
				<AnalyticsList formId={formId} workspaceId={workspaceId} />
			</PermissionGate>
		</PageContainer>
	);
}
