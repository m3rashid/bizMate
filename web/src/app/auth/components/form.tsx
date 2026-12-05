'use client';

import { baseUrl } from '@/api/config';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { PingLoader } from '@/components/lib/loaders';
import { PhoneNumberInput } from '@/components/lib/phoneNumberInput';
import LockClosedIcon from '@heroicons/react/20/solid/LockClosedIcon';
import { Link } from 'next-view-transitions';
import { useRouter } from 'next/navigation';
import { FormEvent, useState } from 'react';
import { toast } from 'sonner';

export type CredentialsAuthFormProps = {
	type: 'login' | 'register';
	next?: string;
};

export function CredentialsAuthForm(props: CredentialsAuthFormProps) {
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
				headers: { 'Content-Type': 'application/json' },
			});

			const data = await res.json();
			if (data && data.success) {
				toast.success(props.type === 'login' ? 'Successfully Logged in' : 'Successfully Created account');
				router.refresh();
				// router.replace('/auth/choose-workspace');
			} else if (res.status === 409) {
				setRegisterError('An account with this email already exists.');
			} else throw new Error(data.message || 'Failed to ' + (props.type === 'login' ? 'login' : 'create account'));
			// TODO: handle redirects
		} catch (err: any) {
			console.log('catch err: ', err);
			toast.error(err.message || (props.type === 'login' ? 'Login failed' : 'Create account failed'));
		} finally {
			setLoading(false);
		}
	}

	return (
		<>
			<form className='flex w-full flex-col gap-4' onSubmit={onSubmit} onChange={() => setRegisterError('')}>
				{props.type === 'register' ? <Input name='name' type='name' label='Name' placeholder='BizMate Hero' required /> : null}

				<Input name='email' type='email' label='Email' placeholder='rashid@bizmate.com' required descriptionText='We will never share your email.' />

				{props.type === 'register' ? <PhoneNumberInput name='phone' label='Phone' /> : null}

				<Input
					placeholder='Shhh...'
					required
					name='password'
					type='password'
					label='Password'
					minLength={8}
					maxLength={72}
					descriptionText={props.type === 'register' ? 'Use 8 to 72 characters.' : undefined}
				/>

				<Button
					type='submit'
					className='mt-2'
					{...(loading ? { RightIcon: <PingLoader /> } : {})}
					LeftIcon={<LockClosedIcon className='h-5 w-5' />}
					label={props.type === 'register' ? 'Register' : 'Login'}
				/>
			</form>

			{registerError ? (
				<p className='text-sm text-danger'>
					{registerError}{' '}
					<Link href={loginHref} className='cursor-pointer text-primary hover:text-danger'>
						Log in instead
					</Link>
				</p>
			) : null}
		</>
	);
}
