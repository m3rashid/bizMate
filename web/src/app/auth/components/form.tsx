'use client';

import { baseUrl } from '@/api/config';
import { getCookieLanguage } from '@/translations/locale';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { PingLoader } from '@/components/lib/loaders';
import { PhoneNumberInput } from '@/components/lib/phoneNumberInput';
import LockClosedIcon from '@heroicons/react/20/solid/LockClosedIcon';
import { Link } from 'next-view-transitions';
import { useRouter } from 'next/navigation';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

export type CredentialsAuthFormProps = {
	type: 'login' | 'register';
	next?: string;
};

export function CredentialsAuthForm(props: CredentialsAuthFormProps) {
	const { t } = useTranslation();
	const router = useRouter();
	const [loading, setLoading] = useState(false);
	const [registerError, setRegisterError] = useState('');
	const loginHref = `/auth/login${props.next ? `?next=${encodeURIComponent(props.next)}` : ''}`;

	async function onSubmit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		e.stopPropagation();
		setRegisterError('');
		setLoading(true);
		try {
			const formData = Object.fromEntries(new FormData(e.currentTarget).entries());
			const res = await fetch(baseUrl + (props.type === 'login' ? '/auth/login' : '/auth/register'), {
				method: 'POST',
				credentials: 'include',
				body: JSON.stringify(formData),
				headers: { 'Content-Type': 'application/json', 'Accept-Language': getCookieLanguage(document.cookie) ?? 'en' },
			});

			const data = await res.json();
			if (data && data.success && data.data) {
				toast.success(props.type === 'login' ? t('Successfully Logged in') : t('Successfully Created account'));
				router.refresh();
				// router.replace('/auth/choose-workspace');
			} else if (data && data.success) {
				// no account was created and no session was set: the email may already
				// be registered, so show the server's generic message instead of
				// confirming it, with the login link below
				setRegisterError(data.message);
			} else throw new Error(data.message || t(props.type === 'login' ? 'Failed to login' : 'Failed to create account'));
			// TODO: handle redirects
		} catch (err: any) {
			console.log('catch err: ', err);
			toast.error(err.message || t(props.type === 'login' ? 'Login failed' : 'Create account failed'));
		} finally {
			setLoading(false);
		}
	}

	return (
		<>
			<form className='flex w-full flex-col gap-4' onSubmit={onSubmit} onChange={() => setRegisterError('')}>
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

				<Button
					type='submit'
					className='mt-2'
					{...(loading ? { RightIcon: <PingLoader /> } : {})}
					LeftIcon={<LockClosedIcon className='h-5 w-5' />}
					label={t(props.type === 'register' ? 'Register' : 'Login')}
				/>
			</form>

			{registerError ? (
				<p className='text-sm text-gray-700'>
					{registerError}{' '}
					<Link href={loginHref} className='cursor-pointer text-primary hover:text-danger'>
						{t('Log in instead')}
					</Link>
				</p>
			) : null}
		</>
	);
}
