'use client';

import { baseUrl } from '@/api/config';
import { getCookieLanguage } from '@/translations/locale';
import { BrandLogo } from '@/components/lib/brandLogo';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { PingLoader } from '@/components/lib/loaders';
import Link from '@/compat/link';
import { FormEvent, useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

type VerificationState = 'verifying' | 'verified' | 'invalid';

export function VerifyEmailForm(props: { token?: string; defaultEmail?: string }) {
	const { t } = useTranslation();
	const [state, setState] = useState<VerificationState>(props.token ? 'verifying' : 'invalid');
	const [loading, setLoading] = useState(false);
	const [resent, setResent] = useState(false);
	// the last email typed on a login/register form: read on the client, after hydration, so the
	// prerendered HTML stays deterministic (the cookie is set by client-side form code)
	const [defaultEmail, setDefaultEmail] = useState(props.defaultEmail);
	useEffect(() => {
		const match = document.cookie.match(/(?:^|; )last-auth-email=([^;]*)/);
		if (match) setDefaultEmail(decodeURIComponent(match[1]));
	}, []);
	// strict mode runs effects twice: the second verify would report the consumed token as invalid and hide the success
	const requested = useRef(false);

	useEffect(() => {
		if (!props.token || requested.current) return;
		requested.current = true;
		// no cancellation flag: strict mode cleanup would discard the only request's answer and leave the page loading forever
		(async () => {
			try {
				const res = await fetch(baseUrl + '/auth/verify-email', {
					method: 'POST',
					credentials: 'include',
					body: JSON.stringify({ token: props.token }),
					headers: { 'Content-Type': 'application/json', 'Accept-Language': getCookieLanguage(document.cookie) ?? 'en' },
				});
				const data = await res.json();
				setState(data?.success ? 'verified' : 'invalid');
			} catch {
				setState('invalid');
			}
		})();
	}, [props.token]);

	async function onResend(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		e.stopPropagation();
		setLoading(true);
		try {
			const formData = Object.fromEntries(new FormData(e.currentTarget).entries());
			await fetch(baseUrl + '/auth/resend-verification', {
				method: 'POST',
				credentials: 'include',
				body: JSON.stringify(formData),
				headers: { 'Content-Type': 'application/json', 'Accept-Language': getCookieLanguage(document.cookie) ?? 'en' },
			});
		} catch {
			// deliberately ignored: the response must not reveal whether the account exists
		} finally {
			setLoading(false);
			setResent(true);
		}
	}

	return (
		<div className='bg-pageBg flex h-full items-center justify-center'>
			<div className='relative flex w-full max-w-96 flex-col gap-4 rounded-lg bg-white px-6 pt-[90px] pb-12 shadow-xs ring-1 ring-gray-100'>
				<BrandLogo className='absolute -top-6 left-6' viewTransitionName='brandLogoImage' />
				<h1 className='absolute top-6 left-[132px] text-xl font-semibold'>{t('Verify your email')}</h1>

				{state === 'verifying' ? (
					<div className='flex items-center gap-2 text-sm text-gray-700'>
						<PingLoader />
						{t('Verifying your email address...')}
					</div>
				) : null}

				{state === 'verified' ? <p className='text-sm text-gray-700'>{t('Your email address has been verified. You can now log in.')}</p> : null}

				{state === 'invalid' ? (
					<div className='flex flex-col gap-3'>
						{props.token ? <p className='text-sm text-gray-700'>{t('This verification link is invalid or has expired.')}</p> : null}
						{resent ? (
							<p className='text-sm text-gray-700'>{t('If an account with that email exists, a verification link has been sent.')}</p>
						) : (
							<form className='flex w-full flex-col gap-4' onSubmit={onResend}>
								<Input
									key={defaultEmail ?? 'empty'}
									name='email'
									type='email'
									label={t('Email')}
									placeholder={t('rashid@bizmate.com')}
									defaultValue={defaultEmail}
									required
								/>
								<Button type='submit' className='mt-2' {...(loading ? { RightIcon: <PingLoader /> } : {})} label={t('Resend verification email')} />
							</form>
						)}
					</div>
				) : null}

				<Link href='/auth/login' className='text-primary hover:text-danger mb-1 cursor-pointer text-center text-sm'>
					{t('Back to login')}
				</Link>
			</div>
		</div>
	);
}
