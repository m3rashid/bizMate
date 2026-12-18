import { getQueryClient } from '@/api/provider';
import { PageLoader } from '@/components/lib/loaders';
import { createRouter } from '@tanstack/react-router';
import { routeTree } from './routeTree.gen';

export function getRouter() {
	const router = createRouter({
		routeTree,
		scrollRestoration: true,
		defaultPreload: 'intent',
		// the SPA shell renders this fallback, so the client's first render matches the prerendered HTML
		defaultPendingComponent: PageLoader,
		context: { queryClient: getQueryClient() },
	});

	return router;
}

declare module '@tanstack/react-router' {
	interface Register {
		router: ReturnType<typeof getRouter>;
	}
}
