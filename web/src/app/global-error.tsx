'use client';

// Last resort: replaces the root layout, so it must render its own html/body.
export default function GlobalError({ reset }: { error: Error & { digest?: string }; reset: () => void }) {
	return (
		<html lang='en'>
			<body>
				<div style={{ display: 'flex', minHeight: '100vh', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', gap: 16, fontFamily: 'sans-serif' }}>
					<h2>Something went wrong</h2>
					<button onClick={reset} style={{ cursor: 'pointer', borderRadius: 6, padding: '8px 16px' }}>
						Try again
					</button>
				</div>
			</body>
		</html>
	);
}
