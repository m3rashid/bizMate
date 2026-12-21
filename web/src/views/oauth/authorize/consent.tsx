import { searchParamsFromSearch } from '@/utils/helpers';
import { useSearch } from '@tanstack/react-router';

import { apiClient, getApiErrorMessage } from '@/api/config';
import { OAuthConsent, OAuthRedirect } from '@/api/generated/contracts';
import { BrandLogo } from '@/components/lib/brandLogo';
import { ApiResponse } from '@/utils/types';
import Link from '@/components/lib/link';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

const scopeLabels: Record<string, string> = {
	'mcp:read': 'Read workspace data',
	'mcp:draft': 'Draft changes',
	'mcp:act': 'Make changes with your approval',
	offline_access: 'Stay connected when you are away',
};

export function AuthorizeConsent() {
	const { t } = useTranslation();
	const searchParams = searchParamsFromSearch(useSearch({ strict: false }));
	const params = searchParams.toString();

	const [details, setDetails] = useState<OAuthConsent | null>(null);
	const [error, setError] = useState('');
	const [workspaceId, setWorkspaceId] = useState('');
	const [granted, setGranted] = useState<string[]>([]);
	const [submitting, setSubmitting] = useState(false);

	useEffect(() => {
		let canceled = false;
		apiClient<ApiResponse<OAuthConsent>>(`/oauth/authorize?${params}`)
			.then((response) => {
				if (canceled) return;
				setDetails(response.data);
				setWorkspaceId(response.data.workspaces[0]?.id ?? '');
				setGranted(response.data.workspaces[0]?.scopes ?? []);
			})
			.catch((err) => {
				if (!canceled) setError(getApiErrorMessage(err));
			});
		return () => {
			canceled = true;
		};
	}, [params]);

	async function decide(decision: 'approve' | 'deny') {
		if (!details) return;
		setSubmitting(true);
		try {
			const response = await apiClient<ApiResponse<OAuthRedirect>>('/oauth/authorize', {
				method: 'POST',
				data: {
					client_id: details.client.id,
					redirect_uri: details.redirect_uri,
					response_type: 'code',
					scope: details.scopes.join(' '),
					state: details.state,
					code_challenge: searchParams.get('code_challenge'),
					code_challenge_method: searchParams.get('code_challenge_method'),
					resource: details.resource,
					workspace_id: workspaceId,
					decision,
					granted_scopes: granted,
				},
			});
			window.location.href = response.data.redirect_to;
		} catch (err) {
			setError(getApiErrorMessage(err));
			setSubmitting(false);
		}
	}

	return (
		<div className='w-full max-w-md rounded-xl bg-white p-6 shadow-sm ring-1 ring-gray-200'>
			<div className='flex items-center gap-2'>
				<BrandLogo imgClassName='h-8 w-8' />
				<p className='text-lg font-semibold text-gray-900'>Bizmate</p>
			</div>

			{error ? (
				<div className='mt-4 rounded-md bg-red-50 p-3 text-sm text-red-700'>
					<p>{error}</p>
					<Link href='/' className='mt-2 inline-block underline'>
						{t('Go back home')}
					</Link>
				</div>
			) : null}

			{!details && !error ? <p className='mt-6 text-sm text-gray-500'>{t('Loading')}…</p> : null}

			{details ? (
				<>
					<h1 className='mt-4 text-lg font-semibold text-gray-900'>
						{t('Connect')} {details.client.name}
					</h1>
					<p className='mt-1 text-sm text-gray-600'>{t('wants to connect to your workspace')}</p>
					{details.client.origin ? <p className='mt-1 text-xs text-gray-500'>{details.client.origin}</p> : null}

					<label className='mt-4 block text-xs font-medium text-gray-700' htmlFor='consent-workspace'>
						{t('Choose a workspace')}
					</label>
					<select
						id='consent-workspace'
						value={workspaceId}
						onChange={(event) => {
							const next = details.workspaces.find((workspace) => workspace.id === event.target.value);
							setWorkspaceId(event.target.value);
							setGranted(next?.scopes ?? []);
						}}
						className='mt-1 w-full rounded-md border border-gray-300 px-2 py-1.5 text-sm'
					>
						{details.workspaces.map((workspace) => (
							<option key={workspace.id} value={workspace.id}>
								{workspace.name}
							</option>
						))}
					</select>

					<fieldset className='mt-4'>
						<legend className='text-xs font-medium text-gray-700'>{t('This agent will be able to')}</legend>
						<div className='mt-2 flex flex-col gap-2'>
							{(details.workspaces.find((workspace) => workspace.id === workspaceId)?.scopes ?? []).map((scope) => (
								<label key={scope} className='flex items-start gap-2 text-sm text-gray-700'>
									<input
										type='checkbox'
										checked={granted.includes(scope)}
										onChange={(event) =>
											setGranted((previous) => (event.target.checked ? [...previous, scope] : previous.filter((item) => item !== scope)))
										}
										className='mt-0.5'
									/>
									<span>{t(scopeLabels[scope] ?? scope)}</span>
								</label>
							))}
						</div>
					</fieldset>

					<div className='mt-6 flex items-center justify-end gap-2'>
						<button
							type='button'
							onClick={() => decide('deny')}
							disabled={submitting}
							className='cursor-pointer rounded-md border border-gray-300 px-3 py-1.5 text-sm font-semibold text-gray-700 hover:bg-gray-50 disabled:opacity-50'
						>
							{t('Deny')}
						</button>
						<button
							type='button'
							onClick={() => decide('approve')}
							disabled={submitting || !workspaceId || granted.length === 0}
							className='cursor-pointer rounded-md bg-gray-900 px-3 py-1.5 text-sm font-semibold text-white hover:bg-gray-700 disabled:cursor-not-allowed disabled:opacity-50'
						>
							{t('Approve connection')}
						</button>
					</div>
				</>
			) : null}
		</div>
	);
}
