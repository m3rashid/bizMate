'use client';

import {
	useBeginPasskeyRegistrationMutation,
	useChangeEmailMutation,
	useChangePasswordMutation,
	useDeleteAccountMutation,
	useDeletePasskeyMutation,
	useDisableTwoFactorMutation,
	useEnableTwoFactorMutation,
	useFinishPasskeyRegistrationMutation,
	useGetAccountQuery,
	useGetAccountSessionsQuery,
	useGetPasskeysQuery,
	useGetSecurityActivityQuery,
	useRegenerateRecoveryCodesMutation,
	useRevokeSessionMutation,
	useSetupTwoFactorMutation,
	useUpdateProfileMutation,
} from '@/api/account';
import { AlertDialog } from '@/components/lib/alertDialog';
import { Button } from '@/components/lib/button';
import { Card } from '@/components/lib/card';
import { Chip } from '@/components/lib/chip';
import { Input } from '@/components/lib/input';
import { PingLoader } from '@/components/lib/loaders';
import { Pagination } from '@/components/lib/pagination';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { useFormatDateTime } from '@/hooks/dateLocale';
import { humanizeActivityCode } from '@/utils/activity';
import { describeUserAgent } from '@/utils/helpers';
import { startRegistration } from '@simplewebauthn/browser';
import { useRouter } from 'next/navigation';
import { QRCodeSVG } from 'qrcode.react';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

const securityFilterOptions = [
	'user_login',
	'two_factor_login',
	'passkey_login',
	'enable_2fa',
	'disable_2fa',
	'regenerate_recovery_codes',
	'add_passkey',
	'remove_passkey',
	'change_password',
	'change_email',
	'revoke_session',
];

export function Account() {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const router = useRouter();
	const { data } = useGetAccountQuery();
	const { data: sessions } = useGetAccountSessionsQuery();
	const updateProfile = useUpdateProfileMutation();
	const changePassword = useChangePasswordMutation();
	const changeEmail = useChangeEmailMutation();
	const revokeSession = useRevokeSessionMutation();
	const deleteAccount = useDeleteAccountMutation({ onSuccess: () => router.push('/auth/login') });
	const [setupData, setSetupData] = useState<{ secret: string; otpauthUri: string } | null>(null);
	const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
	const [newRecoveryCodes, setNewRecoveryCodes] = useState<string[] | null>(null);
	const [deletePassword, setDeletePassword] = useState('');
	const [passkeyProof, setPasskeyProof] = useState('');
	const [securityPage, setSecurityPage] = useState(1);
	const [securityFilters, setSecurityFilters] = useState<{ code?: string; from?: string; to?: string }>({});
	const setupTwoFactor = useSetupTwoFactorMutation({ onSuccess: (secret, otpauthUri) => setSetupData({ secret, otpauthUri }) });
	const enableTwoFactor = useEnableTwoFactorMutation({
		onSuccess: (codes) => {
			setRecoveryCodes(codes);
			setSetupData(null);
		},
	});
	const disableTwoFactor = useDisableTwoFactorMutation();
	const regenerateRecoveryCodes = useRegenerateRecoveryCodesMutation({ onSuccess: setNewRecoveryCodes });
	const { data: passkeys } = useGetPasskeysQuery(!!data?.data?.passkeysEnabled);
	const beginPasskeyRegistration = useBeginPasskeyRegistrationMutation();
	const finishPasskeyRegistration = useFinishPasskeyRegistrationMutation({ onSuccess: () => undefined });
	const deletePasskey = useDeletePasskeyMutation();
	const { data: securityActivity } = useGetSecurityActivityQuery(securityPage, 10, securityFilters);

	const account = data?.data;
	if (!account) {
		return (
			<div className='flex h-52 items-center justify-center'>
				<PingLoader className='h-12 w-12 border-8' />
			</div>
		);
	}

	function onUpdateProfile(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.currentTarget).entries()) as Record<string, string>;
		updateProfile.mutate({
			name: formData.name,
			phone: formData.phone ?? '',
			avatar: formData.avatar ?? '',
			locale: formData.locale || account!.locale,
		});
	}

	function onChangePassword(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		if (!e.currentTarget.reportValidity()) return;
		const form = e.currentTarget;
		const formData = Object.fromEntries(new FormData(form).entries()) as Record<string, string>;
		changePassword.mutate({ currentPassword: formData.currentPassword, newPassword: formData.newPassword });
	}

	function onChangeEmail(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.currentTarget).entries()) as Record<string, string>;
		changeEmail.mutate({ email: formData.email, password: formData.password });
	}

	function onSetupTwoFactor(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.currentTarget).entries()) as Record<string, string>;
		setupTwoFactor.mutate({ password: formData.password ?? '' });
	}

	function onEnableTwoFactor(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.currentTarget).entries()) as Record<string, string>;
		enableTwoFactor.mutate({ code: formData.code });
	}

	function onDisableTwoFactor(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.currentTarget).entries()) as Record<string, string>;
		disableTwoFactor.mutate({ password: formData.password ?? '' });
	}

	function onRegenerateRecoveryCodes(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.currentTarget).entries()) as Record<string, string>;
		regenerateRecoveryCodes.mutate({ password: formData.password ?? '' });
	}

	function downloadCodes(codes: string[]) {
		const blob = new Blob([`BizMate recovery codes\nEach code works once.\n\n${codes.join('\n')}\n`], { type: 'text/plain' });
		const url = URL.createObjectURL(blob);
		const link = document.createElement('a');
		link.href = url;
		link.download = 'bizmate-recovery-codes.txt';
		link.click();
		URL.revokeObjectURL(url);
	}

	async function onRegisterPasskey(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const form = e.currentTarget;
		const formData = Object.fromEntries(new FormData(form).entries()) as Record<string, string>;
		try {
			const begin = await beginPasskeyRegistration.mutateAsync({ password: formData.password ?? '' });
			const credential = await startRegistration({ optionsJSON: begin.publicKey });
			await finishPasskeyRegistration.mutateAsync({ name: formData.name || 'Passkey', credential });
			form.reset();
		} catch {
			// the browser prompt was cancelled or the ceremony failed; the mutation
			// hooks already surfaced API errors
		}
	}

	return (
		<div className='flex max-w-2xl flex-col gap-8 p-2 sm:p-4'>
			<div>
				<h1 className='text-2xl font-bold'>{t('Account Settings')}</h1>
				<p className='text-disabled text-sm'>{t('Manage your profile, security and sessions')}</p>
			</div>

			<Card title={t('Profile')} description={t('Your name, contact details and language')}>
				<form className='flex flex-col gap-4' onSubmit={onUpdateProfile}>
					<Input name='name' label={t('Name')} defaultValue={account.name} required minLength={1} maxLength={50} />
					<Input name='phone' label={t('Phone')} defaultValue={account.phone} maxLength={15} />
					<Input name='avatar' label={t('Avatar URL')} defaultValue={account.avatar} maxLength={500} />
					<SingleSelectInput
						name='locale'
						label={t('Language')}
						default={account.locale}
						options={[
							{ label: 'English', value: 'en' },
							{ label: 'हिन्दी', value: 'hi' },
							{ label: 'اردو', value: 'ur' },
						]}
					/>
					<Button type='submit' className='self-start' label={t('Save changes')} />
				</form>
			</Card>

			{account.provider === 'credentials' ? (
				<>
					<Card title={t('Password')} description={t('Change the password used to log in')}>
						<form className='flex flex-col gap-4' onSubmit={onChangePassword}>
							<Input name='currentPassword' type='password' label={t('Current password')} required minLength={8} maxLength={72} />
							<Input name='newPassword' type='password' label={t('New password')} required minLength={8} maxLength={72} />
							<Button type='submit' variant='simple' className='self-start' label={t('Change password')} />
						</form>
					</Card>

					<Card title={t('Email')} description={t('Changing your email logs you out and requires verifying the new address')}>
						<form className='flex flex-col gap-4' onSubmit={onChangeEmail}>
							<Input name='email' type='email' label={t('New email')} required minLength={5} maxLength={50} />
							<Input name='password' type='password' label={t('Password')} required />
							<Button type='submit' variant='simple' className='self-start' label={t('Change email')} />
						</form>
					</Card>
				</>
			) : null}

			<Card title={t('Two-factor authentication')} description={t('Require a code from your authenticator app when logging in')}>
				{account.twoFactorEnabled ? (
					<>
						<Chip className='bg-success/10 text-success self-start' size='small'>
							{t('Enabled')}
						</Chip>
						<form className='flex flex-col gap-4' onSubmit={onDisableTwoFactor}>
							{account.provider === 'credentials' ? (
								<Input name='password' type='password' label={t('Password')} required />
							) : (
								<Input name='password' label={t('Two-factor or recovery code')} autoComplete='one-time-code' required />
							)}
							<Button type='submit' variant='danger' className='self-start' label={t('Disable two-factor authentication')} />
						</form>
					</>
				) : setupData ? (
					<>
						<div className='flex flex-col items-start gap-4 sm:flex-row sm:items-center'>
							<div className='rounded-lg bg-white p-2 ring-1 ring-gray-100'>
								<QRCodeSVG value={setupData.otpauthUri} size={144} />
							</div>
							<div className='flex min-w-0 flex-col gap-2'>
								<p className='text-sm'>{t('Scan this QR code with your authenticator app')}</p>
								<p className='text-sm'>
									{t('Or enter this secret manually')}: <code className='rounded bg-gray-100 px-2 py-1 break-all'>{setupData.secret}</code>
								</p>
								<p className='text-disabled text-xs break-all'>{setupData.otpauthUri}</p>
							</div>
						</div>
						<form className='flex flex-col gap-4' onSubmit={onEnableTwoFactor}>
							<Input name='code' label={t('Six digit code')} inputMode='numeric' pattern='[0-9]{6}' maxLength={6} required />
							<Button type='submit' className='self-start' label={t('Enable two-factor authentication')} />
						</form>
					</>
				) : (
					<form className='flex flex-col gap-4' onSubmit={onSetupTwoFactor}>
						{account.provider === 'credentials' ? <Input name='password' type='password' label={t('Password')} required /> : null}
						<Button type='submit' variant='simple' className='self-start' label={t('Set up two-factor authentication')} />
					</form>
				)}

				{account.twoFactorEnabled ? (
					<p className='text-disabled text-sm'>
						{t('Recovery codes remaining')}: {account.recoveryCodesRemaining}
					</p>
				) : null}

				{account.twoFactorEnabled && (recoveryCodes || newRecoveryCodes) ? (
					<div className='bg-warning/10 flex flex-col gap-2 rounded-md p-3'>
						<p className='text-sm font-semibold'>{t('Save these recovery codes. Each code works once.')}</p>
						<div className='grid grid-cols-2 gap-1 font-mono text-sm sm:grid-cols-4'>
							{(newRecoveryCodes ?? recoveryCodes)!.map((code) => (
								<span key={code}>{code}</span>
							))}
						</div>
						<Button
							type='button'
							size='small'
							variant='simple'
							className='self-start'
							label={t('Download codes')}
							onClick={() => downloadCodes((newRecoveryCodes ?? recoveryCodes)!)}
						/>
					</div>
				) : null}

				{account.twoFactorEnabled ? (
					<form className='flex flex-col gap-2' onSubmit={onRegenerateRecoveryCodes}>
						<p className='text-sm font-medium'>{t('Regenerate recovery codes')}</p>
						<p className='text-disabled text-xs'>{t('Previously issued codes stop working immediately.')}</p>
						{account.provider === 'credentials' ? (
							<Input name='password' type='password' label={t('Password')} required />
						) : (
							<Input name='password' label={t('Two-factor or recovery code')} autoComplete='one-time-code' required />
						)}
						<Button type='submit' variant='simple' className='self-start' label={t('Regenerate recovery codes')} />
					</form>
				) : null}
			</Card>

			{account.passkeysEnabled ? (
				<Card title={t('Passkeys')} description={t('Sign in with your fingerprint, face or device PIN')}>
					<div className='flex flex-col gap-2'>
						{(passkeys?.data ?? []).map((passkey) => (
							<div key={passkey.id} className='flex items-center justify-between gap-3 rounded-md border border-gray-100 p-3'>
								<div className='min-w-0'>
									<p className='truncate text-sm font-medium'>{passkey.name}</p>
									<p className='text-disabled text-xs'>
										{t('Added')} {formatDateTime(passkey.createdAt)}
										{passkey.lastUsedAt ? ` · ${t('Last used')} ${formatDateTime(passkey.lastUsedAt)}` : ''}
									</p>
								</div>
								<Button
									size='small'
									variant='danger'
									label={t('Remove')}
									onClick={() => deletePasskey.mutate({ id: passkey.id, password: passkeyProof })}
								/>
							</div>
						))}
						{(passkeys?.data ?? []).length === 0 ? <p className='text-disabled text-sm'>{t('No passkeys yet')}</p> : null}
					</div>

					<form className='flex flex-col gap-4' onSubmit={onRegisterPasskey}>
						<Input name='name' label={t('Passkey name')} placeholder='MacBook Touch ID' maxLength={50} />
						{account.provider === 'credentials' ? (
							<Input name='password' type='password' label={t('Password')} required />
						) : (
							<Input name='password' label={t('Two-factor or recovery code')} autoComplete='one-time-code' required />
						)}
						<Button type='submit' className='self-start' label={t('Add a passkey')} />
					</form>

					<Input
						name='passkeyProof'
						value={passkeyProof}
						onChange={(e) => setPasskeyProof(e.target.value)}
						type={account.provider === 'credentials' ? 'password' : 'text'}
						label={t('Proof for removing a passkey')}
						descriptionText={t('Enter your password or a two-factor code before removing a passkey.')}
					/>
				</Card>
			) : null}

			<Card title={t('Active sessions')} description={t('Devices currently logged in to your account')}>
				<div className='flex flex-col gap-2'>
					{(sessions?.data ?? []).map((session) => (
						<div key={session.id} className='flex items-center justify-between gap-3 rounded-md border border-gray-100 p-3'>
							<div className='min-w-0'>
								<p className='truncate text-sm font-medium' title={session.userAgent || undefined}>
									{describeUserAgent(session.userAgent) || t('Unknown device')}
								</p>
								<p className='text-disabled text-xs'>
									{session.ip || '-'} · {formatDateTime(session.lastSeenAt)}
									{session.current ? ` · ${t('This device')}` : ''}
								</p>
							</div>
							<Button
								size='small'
								variant='simple'
								disabled={session.current}
								label={t('Revoke')}
								onClick={() => revokeSession.mutate({ sessionId: session.id })}
							/>
						</div>
					))}
				</div>
			</Card>

			<Card title={t('Security activity')} description={t('Recent security events on your account')}>
				<div className='flex flex-wrap items-end gap-2'>
					<label className='flex flex-col gap-1 text-xs text-gray-700'>
						{t('Event')}
						<select
							className='rounded-md border border-gray-200 bg-white p-2 text-sm'
							value={securityFilters.code ?? ''}
							onChange={(e) => {
								setSecurityPage(1);
								setSecurityFilters((prev) => ({ ...prev, code: e.target.value || undefined }));
							}}
						>
							<option value=''>{t('All events')}</option>
							{securityFilterOptions.map((code) => (
								<option key={code} value={code}>
									{t(humanizeActivityCode(code))}
								</option>
							))}
						</select>
					</label>
					<Input
						type='date'
						name='securityFrom'
						label={t('From')}
						value={securityFilters.from ?? ''}
						onChange={(e) => {
							setSecurityPage(1);
							setSecurityFilters((prev) => ({ ...prev, from: e.target.value || undefined }));
						}}
					/>
					<Input
						type='date'
						name='securityTo'
						label={t('To')}
						value={securityFilters.to ?? ''}
						onChange={(e) => {
							setSecurityPage(1);
							setSecurityFilters((prev) => ({ ...prev, to: e.target.value || undefined }));
						}}
					/>
				</div>

				<div className='flex flex-col divide-y divide-gray-100'>
					{(securityActivity?.data?.docs ?? []).map((entry) => (
						<div key={entry.id} className='flex items-center justify-between gap-3 py-2 text-sm'>
							<span>{t(humanizeActivityCode(entry.code))}</span>
							<span className='text-disabled text-xs'>{formatDateTime(entry.time)}</span>
						</div>
					))}
					{(securityActivity?.data?.docs ?? []).length === 0 ? <p className='text-disabled text-sm'>{t('No security activity yet')}</p> : null}
				</div>

				{securityActivity?.data ? (
					<Pagination
						limit={securityActivity.data.limit}
						count={securityActivity.data.count}
						totalDocs={securityActivity.data.totalDocs}
						page={securityActivity.data.page}
						hasNextPage={securityActivity.data.hasNextPage}
						hasPreviousPage={securityActivity.data.hasPreviousPage}
						onPreviousClick={() => setSecurityPage((page) => Math.max(page - 1, 1))}
						onNextClick={() => setSecurityPage((page) => page + 1)}
					/>
				) : null}
			</Card>

			<Card title={t('Danger zone')} description={t('Delete your account permanently. This cannot be undone.')}>
				<div className='flex flex-col gap-4'>
					{account.provider === 'credentials' ? (
						<Input
							name='deletePassword'
							type='password'
							label={t('Password')}
							required
							value={deletePassword}
							onChange={(e) => setDeletePassword(e.target.value)}
						/>
					) : account.twoFactorEnabled ? (
						<Input
							name='deletePassword'
							label={t('Two-factor or recovery code')}
							autoComplete='one-time-code'
							required
							value={deletePassword}
							onChange={(e) => setDeletePassword(e.target.value)}
						/>
					) : null}
					<AlertDialog
						title={t('Delete account')}
						description={t('Your account and sessions are deleted. Workspaces you own must be transferred or deleted first.')}
						confirmLabel={t('Delete account')}
						confirmAction={() => deleteAccount.mutate({ password: deletePassword })}
					>
						<Button type='button' variant='danger' className='self-start' label={t('Delete account')} />
					</AlertDialog>
				</div>
			</Card>
		</div>
	);
}
