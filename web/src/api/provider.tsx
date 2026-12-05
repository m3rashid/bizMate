'use client';

import { getQueryClientForServer, getApiErrorMessage } from './config';
import { isServer, MutationCache, QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ReactQueryDevtools } from '@tanstack/react-query-devtools';
import { PropsWithChildren } from 'react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

let browserQueryClient: QueryClient | undefined = undefined;

export function getQueryClient(translate: (key: string) => string = (key) => key) {
	if (isServer) {
		// Server: always make a new query client
		// With SSR, we usually want to set some default staleTime above 0 to avoid refetching immediately on the client
		return getQueryClientForServer();
	} else {
		// Browser: make a new query client if we don't already have one
		// This is very important, so we don't re-make a new client if React suspends during the initial render.
		// This may not be needed if we have a suspense boundary BELOW the creation of the query client
		if (!browserQueryClient) {
			browserQueryClient = new QueryClient({
				mutationCache: new MutationCache({
					// keep per-mutation onError handlers in charge; toast for the rest
					onError: (err, _vars, _ctx, mutation) => {
						if (mutation.options.onError) return;
						toast.error(getApiErrorMessage(err, translate('Something went wrong, please try again')));
					},
				}),
				defaultOptions: {
					queries: {
						retry: false,
						refetchOnMount: false,
						refetchOnReconnect: false,
						refetchOnWindowFocus: false,
					},
				},
			});
		}
		return browserQueryClient;
	}
}

export default function TanstackQueryProvider(props: PropsWithChildren) {
	const { i18n } = useTranslation();
	// NOTE: Avoid useState when initializing the query client if you don't
	//       have a suspense boundary between this and the code that may
	//       suspend because React will throw away the client on the initial
	//       render if it suspends and there is no boundary
	const queryClient = getQueryClient((key) => i18n.t(key));

	return (
		<QueryClientProvider client={queryClient}>
			{props.children}
			<ReactQueryDevtools initialIsOpen={false} />
		</QueryClientProvider>
	);
}
