'use client';

import {
	useApprovePendingClientMutation,
	useGetAgentPolicyQuery,
	useGetExternalClientsQuery,
	useRejectPendingClientMutation,
	useRemoveAllowedClientMutation,
	useUpdateAgentPolicyMutation,
} from '@/api/agents/client';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

const inputClass = 'mt-1 w-full rounded-md border border-gray-300 px-2 py-1.5 text-sm outline-none focus:border-gray-400';
const buttonClass =
	'inline-flex cursor-pointer items-center justify-center rounded-md border border-gray-300 px-2.5 py-1.5 text-xs font-semibold text-gray-700 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-50';
const primaryButtonClass =
	'inline-flex cursor-pointer items-center justify-center rounded-md bg-gray-900 px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-gray-700 disabled:cursor-not-allowed disabled:opacity-50';

export function AgentsSettingsTab(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();

	const { data: policyResponse, isPending: policyPending } = useGetAgentPolicyQuery(props.workspaceId);
	const { data: clientsResponse } = useGetExternalClientsQuery(props.workspaceId);
	const updatePolicy = useUpdateAgentPolicyMutation(props.workspaceId);
	const removeClient = useRemoveAllowedClientMutation(props.workspaceId);
	const approveClient = useApprovePendingClientMutation(props.workspaceId);
	const rejectClient = useRejectPendingClientMutation(props.workspaceId);

	const policy = policyResponse?.data;
	const clients = clientsResponse?.data;

	const [enabled, setEnabled] = useState(false);
	const [poolLimit, setPoolLimit] = useState(0);
	const [externalPolicy, setExternalPolicy] = useState<'closed' | 'allowlist' | 'open'>('allowlist');
	const [backgroundEnabled, setBackgroundEnabled] = useState(false);
	const [backgroundLimit, setBackgroundLimit] = useState(0);

	useEffect(() => {
		if (!policy) return;
		setEnabled(policy.enabled);
		setPoolLimit(policy.pool_limit);
		setExternalPolicy(policy.external_policy);
		setBackgroundEnabled(policy.background_enabled);
		setBackgroundLimit(policy.background_limit);
	}, [policy]);

	if (!hasPermission('workspace', PERMISSION_UPDATE)) return <UnAuthorizedPage />;

	function savePolicy(event: React.FormEvent) {
		event.preventDefault();
		updatePolicy.mutate(
			{
				enabled,
				pool_limit: poolLimit,
				external_policy: externalPolicy,
				background_enabled: backgroundEnabled,
				background_limit: backgroundLimit,
				forbidden_object_types: policy?.forbidden_object_types ?? [],
				approval_floor: policy?.approval_floor ?? [],
				period_start: policy?.period_start,
			},
			{ onSuccess: () => toast.success(t('Agent settings saved')) }
		);
	}

	return (
		<div className='flex max-w-3xl flex-col gap-6'>
			<section>
				<h2 className='text-lg font-semibold text-gray-900'>{t('Agent settings')}</h2>
				<p className='mt-1 text-sm text-gray-600'>{t('Agents act for their owner, within the owner permissions and this workspace policy.')}</p>

				{policyPending ? (
					<p className='mt-3 text-sm text-gray-500'>{t('Loading')}…</p>
				) : (
					<form onSubmit={savePolicy} className='mt-3 flex flex-col gap-3 rounded-lg border border-gray-200 p-3'>
						<label className='flex items-center gap-2 text-sm text-gray-700'>
							<input type='checkbox' checked={enabled} onChange={(event) => setEnabled(event.target.checked)} />
							{t('Enable agents in this workspace')}
						</label>

						<div className='grid gap-3 sm:grid-cols-2'>
							<label className='text-xs font-medium text-gray-700'>
								{t('Workspace credit pool')}
								<input
									type='number'
									min={0}
									step={1}
									value={poolLimit}
									onChange={(event) => setPoolLimit(Number(event.target.value))}
									className={inputClass}
								/>
							</label>

							<label className='text-xs font-medium text-gray-700'>
								{t('External connections')}
								<select
									value={externalPolicy}
									onChange={(event) => setExternalPolicy(event.target.value as typeof externalPolicy)}
									className={inputClass}
								>
									<option value='closed'>{t('Closed')}</option>
									<option value='allowlist'>{t('Allowlist')}</option>
									<option value='open'>{t('Open')}</option>
								</select>
							</label>

							<label className='text-xs font-medium text-gray-700'>
								{t('Background run budget')}
								<input
									type='number'
									min={0}
									step={1}
									value={backgroundLimit}
									onChange={(event) => setBackgroundLimit(Number(event.target.value))}
									className={inputClass}
								/>
							</label>

							<label className='flex items-center gap-2 text-sm text-gray-700'>
								<input type='checkbox' checked={backgroundEnabled} onChange={(event) => setBackgroundEnabled(event.target.checked)} />
								{t('Allow scheduled background runs')}
							</label>
						</div>

						<div>
							<button type='submit' disabled={updatePolicy.isPending} className={primaryButtonClass}>
								{t('Save')}
							</button>
						</div>
					</form>
				)}
			</section>

			<section>
				<h2 className='text-lg font-semibold text-gray-900'>{t('Allowed external clients')}</h2>
				<p className='mt-1 text-sm text-gray-600'>{t('Members can only connect clients allowed here.')}</p>

				{clients && clients.allowed.length === 0 ? <p className='mt-3 text-sm text-gray-500'>{t('No clients allowed yet.')}</p> : null}

				<ul className='mt-3 flex flex-col gap-2'>
					{(clients?.allowed ?? []).map((client) => (
						<li key={client.client_id} className='flex flex-wrap items-center justify-between gap-2 rounded-lg border border-gray-200 p-3'>
							<div>
								<p className='text-sm font-medium text-gray-900'>{client.client_name}</p>
								<p className='text-xs text-gray-500'>{client.max_scopes.join(', ')}</p>
							</div>
							<button
								type='button'
								onClick={() => removeClient.mutate(client.client_id, { onSuccess: () => toast.success(t('External client removed')) })}
								disabled={removeClient.isPending}
								className={buttonClass}
							>
								{t('Remove')}
							</button>
						</li>
					))}
				</ul>
			</section>

			<section>
				<h2 className='text-lg font-semibold text-gray-900'>{t('Pending registrations')}</h2>
				<p className='mt-1 text-sm text-gray-600'>{t('Clients that asked to connect with this workspace.')}</p>

				{clients && clients.pending.length === 0 ? <p className='mt-3 text-sm text-gray-500'>{t('No pending registrations.')}</p> : null}

				<ul className='mt-3 flex flex-col gap-2'>
					{(clients?.pending ?? []).map((client) => (
						<li key={client.id} className='flex flex-wrap items-center justify-between gap-2 rounded-lg border border-gray-200 p-3'>
							<div className='min-w-0'>
								<p className='text-sm font-medium text-gray-900'>{client.name}</p>
								<p className='truncate text-xs text-gray-500'>{client.redirect_uris.join(', ')}</p>
							</div>
							<div className='flex gap-2'>
								<button
									type='button'
									onClick={() =>
										approveClient.mutate(
											{ clientId: client.id, max_scopes: ['mcp:read'], require_approval: true },
											{ onSuccess: () => toast.success(t('External client approved')) }
										)
									}
									disabled={approveClient.isPending}
									className={primaryButtonClass}
								>
									{t('Approve')}
								</button>
								<button
									type='button'
									onClick={() => rejectClient.mutate(client.id, { onSuccess: () => toast.success(t('External client rejected')) })}
									disabled={rejectClient.isPending}
									className={buttonClass}
								>
									{t('Reject')}
								</button>
							</div>
						</li>
					))}
				</ul>
			</section>
		</div>
	);
}
