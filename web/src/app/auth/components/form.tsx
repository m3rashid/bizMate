'use client';

import { baseUrl, getApiErrorMessage } from '@/api/config';
import {
	useBeginPasskeyLoginMutation,
	useBeginPasskeyPrimaryLoginMutation,
	useFinishPasskeyLoginMutation,
	useFinishPasskeyPrimaryLoginMutation,
	usePublicConfigQuery,
	useRequestEmailOtpMutation,
} from '@/api/account';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { PingLoader } from '@/components/lib/loaders';
import { PhoneNumberInput } from '@/components/lib/phoneNumberInput';
import { getCookieLanguage } from '@/translations/locale';
import LockClosedIcon from '@heroicons/react/20/solid/LockClosedIcon';
import { startAuthentication } from '@simplewebauthn/browser';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

export type CredentialsAuthFormProps = {
	type: 'login' | 'register';
	next?: string;
	twoFactorChallenge?: string;
};

export function CredentialsAuthForm(props: CredentialsAuthFormProps) {
	const { t } = useTranslation();
	const router = useRouter();
	const [loading, setLoading] = useState(false);
	const [passkeyBusy, setPasskeyBusy] = useState(false);
	const [registerError, setRegisterError] = useState('');
	const [twoFactorChallenge, setTwoFactorChallenge] = useState(props.twoFactorChallenge ?? '');
	const loginHref = `/auth/login${props.next ? `?next=${encodeURIComponent(props.next)}` : ''}`;

	const { data: publicConfig } = usePublicConfigQuery();
	const passkeysEnabled = publicConfig?.data?.passkeysEnabled ?? false;
	const beginPasskeyLogin = useBeginPasskeyLoginMutation();
	const finishPasskeyLogin = useFinishPasskeyLoginMutation();
	const beginPasskeyPrimaryLogin = useBeginPasskeyPrimaryLoginMutation();
	const finishPasskeyPrimaryLogin = useFinishPasskeyPrimaryLoginMutation();
	const requestEmailOtp = useRequestEmailOtpMutation();

	async function onSubmit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		e.stopPropagation();
		setRegisterError('');
		setLoading(true);
		try {
			const formData = Object.fromEntries(new FormData(e.currentTarget).entries());
			// the verify-email page prefills this, so a resend does not ask for it again
			document.cookie = `last-auth-email=${encodeURIComponent(String(formData.email || ''))}; path=/; max-age=600; SameSite=Lax`;
			const res = await fetch(baseUrl + (twoFactorChallenge ? '/auth/login/2fa' : props.type === 'login' ? '/auth/login' : '/auth/register'), {
				method: 'POST',
				credentials: 'include',
				body: JSON.stringify(
					twoFactorChallenge ? { challenge: twoFactorChallenge, code: formData.code, rememberDevice: formData.rememberDevice === 'on' } : formData
				),
				headers: { 'Content-Type': 'application/json', 'Accept-Language': getCookieLanguage(document.cookie) ?? 'en' },
			});

			// a rate-limited or proxied response may not be JSON at all: never
			// surface a parse error to the user
			const data = await res.json().catch(() => null);
			if (res.status === 429) throw new Error(t('Too many requests, please try again later'));
			if (!data) throw new Error(t('Something went wrong, please try again'));
			if (data && data.success && data.data?.twoFactorRequired) {
				setTwoFactorChallenge(data.data.challenge);
				toast.info(data.message);
				return;
			}
			if (data && data.success && data.data) {
				toast.success(props.type === 'login' ? t('Successfully Logged in') : t('Successfully Created account'));
				router.refresh();
			} else if (data && data.success) {
				// no account was created and no session was set: the email may already
				// be registered, so show the server's generic message instead of
				// confirming it, with the login link below
				setRegisterError(data.message);
			} else throw new Error(data.message || t(props.type === 'login' ? 'Failed to login' : 'Failed to create account'));
		} catch (err: any) {
			// a dropped connection is not a login failure: name it instead of
			// showing the browser's raw "Failed to fetch"
			const unreachable = err instanceof TypeError;
			toast.error(
				unreachable
					? t("Can't reach the server. Check your connection and try again.")
					: err.message || t(props.type === 'login' ? 'Login failed' : 'Create account failed')
			);
		} finally {
			setLoading(false);
		}
	}

	async function onPasskeyLogin() {
		setPasskeyBusy(true);
		try {
			const begin = twoFactorChallenge
				? await beginPasskeyLogin.mutateAsync({ challenge: twoFactorChallenge })
				: await beginPasskeyPrimaryLogin.mutateAsync();
			const credential = await startAuthentication({ optionsJSON: begin.publicKey });
			const result = twoFactorChallenge ? await finishPasskeyLogin.mutateAsync(credential) : await finishPasskeyPrimaryLogin.mutateAsync(credential);

			if (result?.success && result.data?.twoFactorRequired) {
				setTwoFactorChallenge(result.data.challenge);
				toast.info(result.message);
			} else if (result?.success && result.data) {
				toast.success(t('Successfully Logged in'));
				router.refresh();
			} else {
				toast.error(result?.message || t('Login failed'));
			}
		} catch (err: any) {
			// closing the browser prompt is not an error worth shouting about
			if (err?.name !== 'NotAllowedError' && err?.name !== 'AbortError') {
				toast.error(getApiErrorMessage(err, t('Passkey login failed')));
			}
		} finally {
			setPasskeyBusy(false);
		}
	}

	async function onEmailOtp() {
		if (!twoFactorChallenge) return;
		try {
			const result = await requestEmailOtp.mutateAsync({ challenge: twoFactorChallenge });
			if (result?.success) toast.success(result.message);
			else toast.error(result?.message || t('Could not send the code'));
		} catch (err) {
			toast.error(getApiErrorMessage(err, t('Could not send the code')));
		}
	}

	return (
		<>
			<form className='flex w-full flex-col gap-4' onSubmit={onSubmit} onChange={() => setRegisterError('')}>
				{twoFactorChallenge ? (
					<>
						<Input name='code' label={t('Two-factor code')} inputMode='numeric' autoComplete='one-time-code' maxLength={9} required />
						<label className='flex items-center gap-2 text-sm text-gray-700'>
							<input type='checkbox' name='rememberDevice' className='h-4 w-4' />
							{t('Trust this device for 30 days')}
						</label>
					</>
				) : (
					<>
						{props.type === 'register' ? <Input name='name' type='name' label={t('Name')} placeholder={t('BizMate Hero')} required /> : null}

						<Input
							name='email'
							type='email'
							label={t('Email')}
							placeholder={t('rashid@bizmate.com')}
							required
							descriptionText={t('We will never share your email.')}
						/>

						{props.type === 'register' ? <PhoneNumberInput name='phone' label={t('Phone')} /> : null}

						<Input
							placeholder={t('Shhh...')}
							required
							name='password'
							type='password'
							label={t('Password')}
							minLength={8}
							maxLength={72}
							descriptionText={props.type === 'register' ? t('Use 8 to 72 characters.') : undefined}
						/>
					</>
				)}

				{!twoFactorChallenge && props.type === 'login' && publicConfig?.data?.googleOauthEnabled ? (
					<Button type='button' variant='simple' label={t('Login with Google')} onClick={() => (window.location.href = `${baseUrl}/auth/google`)} />
				) : null}

				<Button
					type='submit'
					className='mt-2'
					{...(loading ? { RightIcon: <PingLoader /> } : {})}
					LeftIcon={<LockClosedIcon className='h-5 w-5' />}
					label={twoFactorChallenge ? t('Verify') : t(props.type === 'register' ? 'Register' : 'Login')}
				/>

				{twoFactorChallenge && passkeysEnabled ? (
					<Button
						type='button'
						variant='simple'
						disabled={passkeyBusy}
						{...(passkeyBusy ? { RightIcon: <PingLoader /> } : {})}
						label={t('Use a passkey instead')}
						onClick={onPasskeyLogin}
					/>
				) : null}

				{twoFactorChallenge ? <Button type='button' variant='simple' label={t('Email me a code instead')} onClick={onEmailOtp} /> : null}

				{!twoFactorChallenge && props.type === 'login' && passkeysEnabled ? (
					<Button
						type='button'
						variant='simple'
						disabled={passkeyBusy}
						{...(passkeyBusy ? { RightIcon: <PingLoader /> } : {})}
						label={t('Sign in with a passkey')}
						onClick={onPasskeyLogin}
					/>
				) : null}

				{twoFactorChallenge ? (
					<button type='button' className='text-primary hover:text-danger text-sm' onClick={() => setTwoFactorChallenge('')}>
						{t('Back to login')}
					</button>
				) : null}
			</form>

			{registerError ? (
				<p className='text-sm text-gray-700'>
					{registerError}{' '}
					<Link href={loginHref} className='text-primary hover:text-danger cursor-pointer'>
						{t('Log in instead')}
					</Link>
				</p>
			) : null}
		</>
	);
}
