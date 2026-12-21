import { currentUserQuery } from '@/api/session';
import { AuthorizeConsent } from '@/views/oauth/authorize/consent';
import { createFileRoute, redirect } from '@tanstack/react-router';
import { Suspense } from 'react';

export const Route = createFileRoute('/oauth/authorize')({
	beforeLoad: async ({ context, location }) => {
		const user = await context.queryClient.ensureQueryData(currentUserQuery).catch(() => null);
		if (!user) throw redirect({ to: '/auth/login', search: { next: location.href } });
	},
	component: AuthorizePage,
	head: () => ({ meta: [{ title: 'Connect an agent · Bizmate' }] }),
});

function AuthorizePage() {
	return (
		<div className='flex min-h-screen items-center justify-center bg-gray-50 p-4'>
			<Suspense fallback={null}>
				<AuthorizeConsent />
			</Suspense>
		</div>
	);
}
