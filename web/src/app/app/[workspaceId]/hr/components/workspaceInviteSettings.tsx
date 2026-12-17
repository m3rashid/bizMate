import { UnAuthorizedPage } from '@/components/lib/notFound';
import { SendWorkspaceInvite, WorkspacePendingInvites } from '@/components/workspaceInvite';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ } from '@/utils/constants';

export function WorkspaceInviteSettings() {
	const { hasPermission } = usePermission();

	if (!hasPermission('workspace_invite', PERMISSION_READ)) return <UnAuthorizedPage />;
	return (
		<div className='@vmd:flex-row flex grow flex-col justify-between gap-8 overflow-y-auto'>
			<SendWorkspaceInvite />
			<WorkspacePendingInvites />
		</div>
	);
}
