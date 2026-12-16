'use client';

import { getQueryClientForServer, getApiErrorMessage } from './config';
import { isServer, MutationCache, QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ReactQueryDevtools } from '@tanstack/react-query-devtools';
import { PropsWithChildren } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

let browserQueryClient: QueryClient | undefined = undefined;

export function getQueryClient(translate: (key: string) => string = (key) => key) {
	if (isServer) {
		// With SSR, we usually want to set some default staleTime above 0 to avoid refetching immediately on the client
		return getQueryClientForServer();
	} else {
		// important: don't remake the client if React suspends on the initial render (a suspense boundary below makes this moot)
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
	// NOTE: avoid useState to init the query client: without a suspense boundary above, React discards it on suspend
	const queryClient = getQueryClient((key) => i18n.t(key));

	return (
		<QueryClientProvider client={queryClient}>
			{props.children}
			{process.env.NEXT_PUBLIC_SHOW_DEVTOOLS === 'true' ? <ReactQueryDevtools initialIsOpen={false} /> : null}
		</QueryClientProvider>
	);
}
