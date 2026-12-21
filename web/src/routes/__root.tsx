import '@fontsource-variable/inter';
import '@fontsource-variable/noto-sans-devanagari';
import '@fontsource-variable/noto-sans-arabic';
import { setUnauthorizedHandler } from '@/api/config';
import '@/styles/globals.css';
import '@xyflow/react/dist/style.css';
import { PageLoader } from '@/components/lib/loaders';
import { PageNotFound } from '@/components/lib/notFound';
import { getLocaleDirection } from '@/translations/locale';
import { TranslationProvider } from '@/translations/provider';
import CheckCircleIcon from '@heroicons/react/20/solid/CheckCircleIcon';
import ExclamationTriangleIcon from '@heroicons/react/20/solid/ExclamationTriangleIcon';
import InformationCircleIcon from '@heroicons/react/20/solid/InformationCircleIcon';
import XCircleIcon from '@heroicons/react/20/solid/XCircleIcon';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ReactQueryDevtools } from '@tanstack/react-query-devtools';
import { createRootRouteWithContext, HeadContent, Outlet, Scripts, useRouter } from '@tanstack/react-router';
import type { ErrorComponentProps } from '@tanstack/react-router';
import { ReactNode, useEffect } from 'react';
import { Toaster } from 'sonner';

// Keep in sync with translations/locale.ts: the cookie must win over the prerendered
// default before first paint, so it runs inline in <head> instead of after hydration.
const localeScript = `(function(){try{var m=document.cookie.match(/(?:^|; )bizmate-locale=([^;]*)/);var l=m?decodeURIComponent(m[1]):'en';var d={en:'ltr',hi:'ltr',ur:'rtl',ar:'rtl'};document.documentElement.lang=l;document.documentElement.dir=d[l]||'ltr';}catch(e){}})()`;

export const Route = createRootRouteWithContext<{ queryClient: QueryClient }>()({
	head: () => ({
		meta: [
			{ charSet: 'utf-8' },
			{ name: 'viewport', content: 'width=device-width, initial-scale=1' },
			{ title: 'Bizmate' },
			{ name: 'description', content: 'Bizmate' },
		],
		links: [{ rel: 'icon', href: '/favicon.ico' }],
	}),
	component: RootComponent,
	pendingComponent: PageLoader,
	notFoundComponent: NotFound,
	errorComponent: RootError,
});

function RootComponent() {
	const { queryClient } = Route.useRouteContext();
	const router = useRouter();

	// a dead session redirects through the router instead of reloading the document mid-navigation
	useEffect(() => setUnauthorizedHandler((next) => router.navigate({ href: `/auth/login?next=${encodeURIComponent(next)}`, replace: true })), [router]);

	return (
		<RootDocument>
			<QueryClientProvider client={queryClient}>
				<TranslationProvider language='en'>
					<Outlet />
					{import.meta.env.VITE_SHOW_DEVTOOLS === 'true' ? <ReactQueryDevtools initialIsOpen={false} /> : null}
				</TranslationProvider>
			</QueryClientProvider>
		</RootDocument>
	);
}

function RootDocument({ children }: Readonly<{ children: ReactNode }>) {
	return (
		// lang/dir are rewritten by localeScript before paint, so the prerendered values may differ
		<html lang='en' dir={getLocaleDirection('en')} suppressHydrationWarning>
			<head>
				<HeadContent />
				<script dangerouslySetInnerHTML={{ __html: localeScript }} />
			</head>
			<body className='@container font-sans'>
				{children}
				<Toaster
					duration={5000}
					position='top-center'
					pauseWhenPageIsHidden
					icons={{
						error: <XCircleIcon />,
						success: <CheckCircleIcon />,
						info: <InformationCircleIcon />,
						warning: <ExclamationTriangleIcon />,
					}}
					toastOptions={{
						unstyled: true,
						classNames: {
							icon: 'w-6 h-6',
							error: 'border-red-100 text-red-400',
							info: 'border-blue-100 text-blue-400',
							success: 'border-green-200 text-green-400',
							warning: 'border-yellow-200 text-yellow-400',
							title: 'text-black font-sans font-medium text-sm',
							toast: 'flex w-full gap-2 rounded-md border border-l-4 bg-white p-2 shadow-lg items-center',
						},
					}}
				/>
				<Scripts />
			</body>
		</html>
	);
}

function NotFound() {
	return <PageNotFound />;
}

// Route-level boundary: a failed page keeps the shell usable instead of a bare error screen.
function RootError({ reset }: ErrorComponentProps) {
	return (
		<div className='flex min-h-96 flex-col items-center justify-center gap-4 p-6 text-center'>
			<h2 className='text-lg font-semibold text-gray-900'>Something went wrong</h2>
			<p className='max-w-md text-sm text-gray-500'>The page could not be loaded. Your data was not changed.</p>
			<button onClick={reset} className='bg-primary hover:bg-primaryDark cursor-pointer rounded-md px-4 py-2 text-sm font-medium text-white'>
				Try again
			</button>
		</div>
	);
}
