'use client';

import { baseUrl } from '@/api/config';
import { BrandLogo } from '@/components/lib/brandLogo';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { PingLoader } from '@/components/lib/loaders';
import { Link } from 'next-view-transitions';
import { useRouter } from 'next/navigation';
import { FormEvent, useState } from 'react';
import { toast } from 'sonner';

export function ResetPasswordForm(props: { token?: string }) {
	const router = useRouter();
	const [loading, setLoading] = useState(false);
	const [invalidToken, setInvalidToken] = useState(!props.token);
	const [confirmError, setConfirmError] = useState('');

	async function onSubmit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		e.stopPropagation();

		const formData = Object.fromEntries(new FormData(e.currentTarget).entries());
		if (formData.password !== formData.confirmPassword) {
			setConfirmError("Passwords don't match");
			return;
		}
		setConfirmError('');

		setLoading(true);
		try {
			const res = await fetch(baseUrl + '/auth/reset-password', {
				method: 'POST',
				credentials: 'include',
				body: JSON.stringify({ token: props.token, password: formData.password }),
				headers: { 'Content-Type': 'application/json' },
			});
			const data = await res.json();

			if (data && data.success) {
				toast.success('Password reset successfully');
				router.replace('/auth/login');
				return;
			}

			if (res.status === 400) {
				setInvalidToken(true);
				return;
			}

			toast.error(data?.message || 'Failed to reset password');
		} catch (err: any) {
			toast.error(err.message || 'Failed to reset password');
		} finally {
			setLoading(false);
		}
	}

	return (
		<div className='flex h-full items-center justify-center bg-pageBg'>
			<div className='relative flex w-full max-w-96 flex-col gap-4 rounded-lg bg-white px-6 pb-12 pt-[90px] shadow-lg'>
				<BrandLogo className='absolute -top-6 left-6' />
				<h2 className='absolute left-[132px] top-6 text-xl font-semibold'>Reset Password</h2>

				{invalidToken ? (
					<div className='flex flex-col gap-3'>
						<p className='text-sm text-gray-700'>This password reset link is invalid or has expired.</p>
						<Link href='/auth/forgot-password' className='cursor-pointer text-center text-sm text-primary hover:text-danger'>
							Request a new reset link
						</Link>
					</div>
				) : (
					<form className='flex w-full flex-col gap-4' onSubmit={onSubmit}>
						<Input
							name='password'
							type='password'
							label='New password'
							placeholder='Shhh...'
							minLength={8}
							maxLength={72}
							descriptionText='Use 8 to 72 characters.'
							required
						/>
						<Input
							name='confirmPassword'
							type='password'
							label='Confirm new password'
							placeholder='Shhh...'
							minLength={8}
							maxLength={72}
							errorText={confirmError}
							required
						/>
						<Button type='submit' className='mt-2' {...(loading ? { RightIcon: <PingLoader /> } : {})} label='Reset password' />
					</form>
				)}

				<Link href='/auth/login' className='mb-1 cursor-pointer text-center text-sm text-primary hover:text-danger'>
					Back to login
				</Link>
			</div>
		</div>
	);
}
