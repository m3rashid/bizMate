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
		<div className='bg-pageBg flex h-full items-center justify-center'>
			<div className='relative flex w-full max-w-96 flex-col gap-4 rounded-lg bg-white px-6 pt-[90px] pb-12 shadow-xs ring-1 ring-gray-100'>
				<BrandLogo className='absolute -top-6 left-6' viewTransitionName='brandLogoImage' />
				<h1 className='absolute top-6 left-[132px] text-xl font-semibold'>
					{props.type === 'login' ? t('Login to continue') : t('Register to get started')}
				</h1>

				<CredentialsAuthForm type={props.type} next={nextPath} twoFactorChallenge={props.twoFactorChallenge} />
				{props.type === 'login' ? (
					<Link href='/auth/forgot-password' className='text-primary hover:text-danger cursor-pointer text-center text-sm'>
						{t('Forgot password?')}
					</Link>
				) : null}
				{props.type === 'login' ? (
					<Link href='/auth/verify-email' className='text-primary hover:text-danger cursor-pointer text-center text-sm'>
						{t('Resend verification email')}
					</Link>
				) : null}
				<Link
					href={(props.type === 'login' ? '/auth/register' : '/auth/login') + next}
					className='text-primary hover:text-danger mb-1 cursor-pointer text-center text-sm'
				>
					{props.type === 'login' ? t("Don't have an account? Register instead") : t('Already have an account? Login instead')}
				</Link>
			</div>
		</div>
	);
}
