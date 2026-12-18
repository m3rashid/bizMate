import { ComponentType, lazy, ReactNode, Suspense } from 'react';

// shortcut: compat shim while migrating off next/dynamic. ssr is not applicable in the
// client-only app subtree; loading maps to the Suspense fallback.
export default function dynamic(importer: () => Promise<unknown>, options?: { ssr?: boolean; loading?: () => ReactNode }) {
	const Lazy = lazy(async () => {
		const module = (await importer()) as { default?: ComponentType<any> } & Record<string, unknown>;
		return { default: (module.default ?? module) as ComponentType<any> };
	});

	return function DynamicComponent(props: any) {
		return (
			<Suspense fallback={options?.loading?.() ?? null}>
				<Lazy {...props} />
			</Suspense>
		);
	};
}
