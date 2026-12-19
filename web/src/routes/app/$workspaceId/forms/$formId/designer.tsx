import { FormDesignerComponent } from '@/components/apps/forms/designer';
import { PageNotFound } from '@/components/lib/notFound';
import { PermissionGate } from '@/components/lib/permissionGate';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/forms/$formId/designer')({
	component: FormDesigner,
	head: () => metadataToHead(createDefaultMeta('Design forms')),
});

function FormDesigner() {
	const { workspaceId, formId } = Route.useParams();
	if (!isUuid(formId)) return <PageNotFound />;

	return (
		<PageContainer workspaceId={workspaceId} bodyClassName='p-0 @vsm:p-0'>
			<div className='flex h-full flex-col'>
				<div className='min-h-0 flex-1'>
					<PermissionGate objectType='form' level={PERMISSION_UPDATE}>
						<FormDesignerComponent formId={formId} workspaceId={workspaceId} />
					</PermissionGate>
				</div>
			</div>
		</PageContainer>
	);
}
