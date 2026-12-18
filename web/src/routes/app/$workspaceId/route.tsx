import { workspacesQuery } from '@/api/session';
import { checkWorkspaceExists } from '@/api/workspaces/client';
import { WorkspaceNotFound } from '@/components/lib/notFound';
import { isPublicFormPath } from '@/utils/authRedirect';
import { isUuid } from '@/utils/helpers';
import { createFileRoute, notFound, Outlet } from '@tanstack/react-router';

export const Route = createFileRoute('/app/$workspaceId')({
	beforeLoad: async ({ context, params, location }) => {
		if (!isUuid(params.workspaceId)) throw notFound();

		// anonymous filling: only the workspace must exist, membership is irrelevant
		if (isPublicFormPath(location.pathname)) {
			if (!(await checkWorkspaceExists(params.workspaceId))) throw notFound();
			return;
		}

		const workspaces = await context.queryClient.ensureQueryData(workspacesQuery).catch(() => null);
		if (!workspaces?.data?.some((workspace) => workspace.id === params.workspaceId)) throw notFound();
	},
	component: () => <Outlet />,
	notFoundComponent: () => <WorkspaceNotFound />,
});
