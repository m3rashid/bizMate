import { currentUserQuery, workspacesQuery } from '@/api/session';
import { isPublicFormPath, safeNextAppPath } from '@/utils/authRedirect';
import { createFileRoute, Outlet, redirect } from '@tanstack/react-router';

export const Route = createFileRoute('/app')({
	beforeLoad: async ({ context, location }) => {
		// public form fill pages stay reachable without a session, exactly like the old middleware exemption
		if (isPublicFormPath(location.pathname)) return;

		const user = await context.queryClient.ensureQueryData(currentUserQuery).catch(() => null);
		if (!user) {
			const next = safeNextAppPath(location.href, window.location.origin) ?? '/app';
			throw redirect({ to: '/auth/login', search: { next } });
		}

		// warm the workspace list so the picker and the workspace guard are instant
		await context.queryClient.ensureQueryData(workspacesQuery).catch(() => null);
		return { user };
	},
	component: () => <Outlet />,
});
