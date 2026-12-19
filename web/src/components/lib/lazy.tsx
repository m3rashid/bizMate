import { ComponentType, lazy, ReactNode, Suspense } from 'react';

// lazyComponent code-splits a component and renders fallback while its chunk loads.
export function lazyComponent(importer: () => Promise<{ default: ComponentType<any> }>, fallback: ReactNode = null) {
	const Lazy = lazy(importer);
	return function LazyComponent(props: any) {
		return (
			<Suspense fallback={fallback}>
				<Lazy {...props} />
			</Suspense>
		);
	};
}
