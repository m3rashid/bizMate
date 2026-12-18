import { getQueryClient } from '@/api/provider';
import { useLocation, useNavigate, useParams as useRouterParams, useRouter as useTanStackRouter, useSearch } from '@tanstack/react-router';

// shortcut: compat shims while migrating off next/navigation; replace with typed router APIs per route.

export function usePathname() {
	return useLocation({ select: (location) => location.pathname });
}

export function useParams() {
	return useRouterParams({ strict: false });
}

export function useSearchParams() {
	const search = useSearch({ strict: false }) as Record<string, unknown>;
	const params = new URLSearchParams();
	for (const [key, value] of Object.entries(search)) {
		for (const item of Array.isArray(value) ? value : [value]) {
			if (item !== undefined && item !== null) params.append(key, String(item));
		}
	}
	return params;
}

export function useRouter() {
	const navigate = useNavigate();
	const router = useTanStackRouter();
	return {
		push: (href: string) => navigate({ href }),
		replace: (href: string) => navigate({ href, replace: true }),
		back: () => router.history.back(),
		// Next's refresh re-runs server components for the current route: here that means
		// invalidating both the router matches and the query cache the data actually lives in
		refresh: () => {
			router.invalidate();
			getQueryClient().invalidateQueries();
		},
		prefetch: () => {},
	};
}
