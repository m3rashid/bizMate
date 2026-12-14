import { Suspense } from 'react';
import { AuthorizeConsent } from './consent';

export default function AuthorizePage() {
	return (
		<div className='flex min-h-screen items-center justify-center bg-gray-50 p-4'>
			<Suspense fallback={null}>
				<AuthorizeConsent />
			</Suspense>
		</div>
	);
}

export const metadata = { title: 'Connect an agent · Bizmate' };
