'use client';

// Workspace-level boundary: renders inside the workspace layout, so the
// header and navigation stay usable while the failed page can be retried.
export default function WorkspaceError({ reset }: { error: Error & { digest?: string }; reset: () => void }) {
	return (
		<div className='flex min-h-96 flex-col items-center justify-center gap-4 p-6 text-center'>
			<h2 className='text-lg font-semibold text-gray-900'>This page could not be loaded</h2>
			<button onClick={reset} className='bg-primary hover:bg-primaryDark cursor-pointer rounded-md px-4 py-2 text-sm font-medium text-white'>
				Try again
			</button>
		</div>
	);
}
