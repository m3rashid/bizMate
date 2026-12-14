'use client';

import { baseUrl } from '@/api/config';
import { getCookieLanguage } from '@/translations/locale';
import { BrandLogo } from '@/components/lib/brandLogo';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { PingLoader } from '@/components/lib/loaders';
import { Link } from 'next-view-transitions';
import { useRouter } from 'next/navigation';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

// the API verifies the signature on submit; expiry is readable here, so an
// expired link is rejected before the user types a new password
function resetTokenExpired(token?: string) {
	if (!token) return true;
	try {
		const encoded = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/');
		const claims = JSON.parse(atob(encoded.padEnd(Math.ceil(encoded.length / 4) * 4, '=')));
		return typeof claims.exp === 'number' && claims.exp * 1000 < Date.now();
	} catch {
		return true;
	}
}

export function ResetPasswordForm(props: { token?: string }) {
	const { t } = useTranslation();
	const router = useRouter();
	const [loading, setLoading] = useState(false);
	const [invalidToken, setInvalidToken] = useState(resetTokenExpired(props.token));
	const [confirmError, setConfirmError] = useState('');

	async function onSubmit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		e.stopPropagation();

		const formData = Object.fromEntries(new FormData(e.currentTarget).entries());
		if (formData.password !== formData.confirmPassword) {
			setConfirmError(t("Passwords don't match"));
			return;
		}
		setConfirmError('');

		setLoading(true);
		try {
			const res = await fetch(baseUrl + '/auth/reset-password', {
				method: 'POST',
				credentials: 'include',
				body: JSON.stringify({ token: props.token, password: formData.password }),
				headers: { 'Content-Type': 'application/json', 'Accept-Language': getCookieLanguage(document.cookie) ?? 'en' },
			});
			const data = await res.json().catch(() => null);
			if (res.status === 429) {
				toast.error(t('Too many requests, please try again later'));
				return;
			}

			if (data && data.success) {
				toast.success(t('Password reset successfully'));
				router.replace('/auth/login');
				return;
			}

			if (res.status === 400) {
				setInvalidToken(true);
				return;
			}

			toast.error(data?.message || t('Failed to reset password'));
		} catch (err: any) {
			toast.error(err.message || t('Failed to reset password'));
		} finally {
			setLoading(false);
		}
	}

	return (
		<div className='bg-pageBg flex h-full items-center justify-center'>
			<div className='relative flex w-full max-w-96 flex-col gap-4 rounded-lg bg-white px-6 pt-[90px] pb-12 shadow-xs ring-1 ring-gray-100'>
				<BrandLogo className='absolute -top-6 left-6' viewTransitionName='brandLogoImage' />
				<h1 className='absolute top-6 left-[132px] text-xl font-semibold'>{t('Reset password')}</h1>

				{invalidToken ? (
					<div className='flex flex-col gap-3'>
						<p className='text-sm text-gray-700'>{t('This password reset link is invalid or has expired.')}</p>
						<Link href='/auth/forgot-password' className='text-primary hover:text-danger cursor-pointer text-center text-sm'>
							{t('Request a new reset link')}
						</Link>
					</div>
				) : (
					<form className='flex w-full flex-col gap-4' onSubmit={onSubmit}>
						<Input
							name='password'
							type='password'
							label={t('New password')}
							placeholder={t('Shhh...')}
							minLength={8}
							maxLength={72}
							descriptionText={t('Use 8 to 72 characters.')}
							required
						/>
						<Input
							name='confirmPassword'
							type='password'
							label={t('Confirm new password')}
							placeholder={t('Shhh...')}
							minLength={8}
							maxLength={72}
							errorText={confirmError}
							required
						/>
						<Button type='submit' className='mt-2' {...(loading ? { RightIcon: <PingLoader /> } : {})} label={t('Reset password')} />
					</form>
				)}

				<Link href='/auth/login' className='text-primary hover:text-danger mb-1 cursor-pointer text-center text-sm'>
					{t('Back to login')}
				</Link>
			</div>
		</div>
	);
}
