'use client';

import { baseUrl } from '@/api/config';
import { getCookieLanguage } from '@/translations/locale';
import { BrandLogo } from '@/components/lib/brandLogo';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { PingLoader } from '@/components/lib/loaders';
import { Link } from 'next-view-transitions';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

export function ForgotPasswordForm() {
	const { t } = useTranslation();
	const [loading, setLoading] = useState(false);
	const [submitted, setSubmitted] = useState(false);

	async function onSubmit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		e.stopPropagation();
		setLoading(true);
		try {
			const formData = Object.fromEntries(new FormData(e.currentTarget).entries());
			await fetch(baseUrl + '/auth/forgot-password', {
				method: 'POST',
				credentials: 'include',
				body: JSON.stringify(formData),
				headers: { 'Content-Type': 'application/json', 'Accept-Language': getCookieLanguage(document.cookie) ?? 'en' },
			});
		} catch {
			// deliberately ignored: the response must not reveal whether the account exists
		} finally {
			setLoading(false);
			setSubmitted(true);
		}
	}

	return (
		<div className='flex h-full items-center justify-center bg-pageBg'>
			<div className='relative flex w-full max-w-96 flex-col gap-4 rounded-lg bg-white px-6 pb-12 pt-[90px] shadow-sm ring-1 ring-gray-100'>
				<BrandLogo className='absolute -top-6 left-6' viewTransitionName='brandLogoImage' />
				<h1 className='absolute left-[132px] top-6 text-xl font-semibold'>{t('Forgot password')}</h1>

				{submitted ? (
					<p className='text-sm text-gray-700'>
						{t('If an account with that email exists, a password reset link has been sent. Check your inbox and spam folder.')}
					</p>
				) : (
					<form className='flex w-full flex-col gap-4' onSubmit={onSubmit}>
						<Input name='email' type='email' label={t('Email')} placeholder={t('rashid@bizmate.com')} required />
						<Button type='submit' className='mt-2' {...(loading ? { RightIcon: <PingLoader /> } : {})} label={t('Send reset link')} />
					</form>
				)}

				<Link href='/auth/login' className='mb-1 cursor-pointer text-center text-sm text-primary hover:text-danger'>
					{t('Back to login')}
				</Link>
			</div>
		</div>
	);
}
