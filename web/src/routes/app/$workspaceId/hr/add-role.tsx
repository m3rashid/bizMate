import { AddEditRole } from '@/views/app/[workspaceId]/hr/components/addEditRole';
import { PermissionGate } from '@/components/lib/permissionGate';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { TranslatedText } from '@/translations/translatedText';
import { PERMISSION_CREATE } from '@/utils/constants';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/hr/add-role')({
	component: AddRole,
	head: () => metadataToHead(createDefaultMeta('Add Role', 'Add a new role for this workspace')),
});

function AddRole() {
	const { workspaceId } = Route.useParams();
	return (
		<PageContainer workspaceId={workspaceId} bodyClassName='flex flex-col'>
			{/* the whole page is permission-gated, heading included: a member must not even see it */}
			<PermissionGate objectType='role' level={PERMISSION_CREATE}>
				<div className='mb-8'>
					<h1 className='text-2xl leading-6 font-semibold text-gray-900'>
						<TranslatedText text='Add Role' />
					</h1>
					<p className='mt-2 text-sm text-gray-700'>
						<TranslatedText text='Add a new role for this workspace' />
					</p>
				</div>
				<AddEditRole workspaceId={workspaceId} />
			</PermissionGate>
		</PageContainer>
	);
}
