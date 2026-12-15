'use client';

// Route-level boundary: a failed page keeps the shell (header, navigation)
// usable instead of falling through to Next's bare error screen.
export default function Error({ reset }: { error: Error & { digest?: string }; reset: () => void }) {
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
