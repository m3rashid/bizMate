'use client';

import { CredentialsAuthForm, CredentialsAuthFormProps } from './form';
import { BrandLogo } from '@/components/lib/brandLogo';
import { Link } from 'next-view-transitions';
import { useTranslation } from 'react-i18next';

export type AuthRootProps = {
	type: CredentialsAuthFormProps['type'];
	next?: string;
	twoFactorChallenge?: string;
};

export function AuthRoot(props: AuthRootProps) {
	const { t } = useTranslation();
	const nextPath = typeof props.next === 'string' && props.next.startsWith('/app') ? props.next : undefined;
	const next = nextPath ? `?next=${encodeURIComponent(nextPath)}` : '';

	return (
		<div className='flex h-full items-center justify-center bg-pageBg'>
			<div className='relative flex w-full max-w-96 flex-col gap-4 rounded-lg bg-white px-6 pb-12 pt-[90px] shadow-xs ring-1 ring-gray-100'>
				<BrandLogo className='absolute -top-6 left-6' viewTransitionName='brandLogoImage' />
				<h1 className='absolute left-[132px] top-6 text-xl font-semibold'>
					{props.type === 'login' ? t('Login to continue') : t('Register to get started')}
				</h1>

				<CredentialsAuthForm type={props.type} next={nextPath} twoFactorChallenge={props.twoFactorChallenge} />
				{props.type === 'login' ? (
					<Link href='/auth/forgot-password' className='cursor-pointer text-center text-sm text-primary hover:text-danger'>
						{t('Forgot password?')}
					</Link>
				) : null}
				{props.type === 'login' ? (
					<Link href='/auth/verify-email' className='cursor-pointer text-center text-sm text-primary hover:text-danger'>
						{t('Resend verification email')}
					</Link>
				) : null}
				<Link
					href={(props.type === 'login' ? '/auth/register' : '/auth/login') + next}
					className='mb-1 cursor-pointer text-center text-sm text-primary hover:text-danger'
				>
					{props.type === 'login' ? t("Don't have an account? Register instead") : t('Already have an account? Login instead')}
				</Link>
			</div>
		</div>
	);
}
