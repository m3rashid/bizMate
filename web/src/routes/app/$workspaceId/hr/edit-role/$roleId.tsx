import { EditRoleComponent } from '@/views/app/[workspaceId]/hr/edit-role/components/editRole';
import { PageNotFound } from '@/components/lib/notFound';
import { PermissionGate } from '@/components/lib/permissionGate';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId/hr/edit-role/$roleId')({
	component: EditRole,
	head: () => metadataToHead(createDefaultMeta('Edit Role', "Update this role's permissions")),
});

function EditRole() {
	const { workspaceId, roleId } = Route.useParams();
	if (!isUuid(roleId)) return <PageNotFound />;

	return (
		<PageContainer workspaceId={workspaceId} bodyClassName='flex flex-col'>
			<PermissionGate objectType='role' level={PERMISSION_UPDATE}>
				<EditRoleComponent workspaceId={workspaceId} roleId={roleId} />
			</PermissionGate>
		</PageContainer>
	);
}
