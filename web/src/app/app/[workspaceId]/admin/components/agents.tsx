'use client';

import {
	useAllowClientMutation,
	useApprovePendingClientMutation,
	useGetAgentPolicyQuery,
	useGetAgentsQuery,
	useGetExternalClientsQuery,
	useRejectPendingClientMutation,
	useRemoveAllowedClientMutation,
	useUpdateAgentPolicyMutation,
} from '@/api/agents/client';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import CheckIcon from '@heroicons/react/24/outline/CheckIcon';
import XMarkIcon from '@heroicons/react/24/outline/XMarkIcon';
import Link from '@/compat/link';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

const inputClass = 'mt-1 w-full rounded-md border border-gray-300 px-2 py-1.5 text-sm outline-none focus:border-gray-400';
const buttonClass =
	'inline-flex cursor-pointer items-center justify-center rounded-md border border-gray-300 px-2.5 py-1.5 text-xs font-semibold text-gray-700 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-50';
const primaryButtonClass =
	'inline-flex cursor-pointer items-center justify-center rounded-md bg-gray-900 px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-gray-700 disabled:cursor-not-allowed disabled:opacity-50';

const MCP_SCOPES = ['mcp:read', 'mcp:draft', 'mcp:act'];

function ClientPolicyFields(props: {
	scopes: string[];
	onScopes: (scopes: string[]) => void;
	requireApproval: boolean;
	onRequireApproval: (value: boolean) => void;
}) {
	return (
		<div className='mt-2 flex flex-wrap items-center gap-3'>
			{MCP_SCOPES.map((scope) => (
				<label key={scope} className='flex items-center gap-1 text-xs text-gray-600'>
					<input
						type='checkbox'
						checked={props.scopes.includes(scope)}
						onChange={(event) => props.onScopes(event.target.checked ? [...props.scopes, scope] : props.scopes.filter((item) => item !== scope))}
					/>
					{scope}
				</label>
			))}
			<label className='flex items-center gap-1 text-xs text-gray-600'>
				<input type='checkbox' checked={props.requireApproval} onChange={(event) => props.onRequireApproval(event.target.checked)} />
				Require admin approval per connection
			</label>
		</div>
	);
}

function AllowedClientRow(props: {
	workspaceId: string;
	client: { client_id: string; client_name: string; max_scopes: string[]; require_approval: boolean };
}) {
	const { t } = useTranslation();
	const [scopes, setScopes] = useState(props.client.max_scopes);
	const [requireApproval, setRequireApproval] = useState(props.client.require_approval);
	const allowClient = useAllowClientMutation(props.workspaceId);
	const removeClient = useRemoveAllowedClientMutation(props.workspaceId);

	return (
		<li className='rounded-lg border border-gray-200 p-3'>
			<p className='text-sm font-medium text-gray-900'>{props.client.client_name}</p>
			<ClientPolicyFields scopes={scopes} onScopes={setScopes} requireApproval={requireApproval} onRequireApproval={setRequireApproval} />
			<div className='mt-2 flex gap-2'>
				<button
					type='button'
					onClick={() =>
						allowClient.mutate(
							{ client_id: props.client.client_id, max_scopes: scopes, require_approval: requireApproval },
							{ onSuccess: () => toast.success(t('External client updated')) }
						)
					}
					disabled={allowClient.isPending || scopes.length === 0}
					className={primaryButtonClass}
				>
					{t('Save')}
				</button>
				<button
					type='button'
					onClick={() => removeClient.mutate(props.client.client_id, { onSuccess: () => toast.success(t('External client removed')) })}
					disabled={removeClient.isPending}
					className={buttonClass}
				>
					{t('Remove')}
				</button>
			</div>
		</li>
	);
}

function PendingClientRow(props: { workspaceId: string; client: { id: string; name: string; redirect_uris: string[] } }) {
	const { t } = useTranslation();
	const [scopes, setScopes] = useState<string[]>(['mcp:read']);
	const [requireApproval, setRequireApproval] = useState(true);
	const approveClient = useApprovePendingClientMutation(props.workspaceId);
	const rejectClient = useRejectPendingClientMutation(props.workspaceId);

	return (
		<li className='rounded-lg border border-gray-200 p-3'>
			<p className='text-sm font-medium text-gray-900'>{props.client.name}</p>
			<p className='truncate text-xs text-gray-500'>{props.client.redirect_uris.join(', ')}</p>
			<ClientPolicyFields scopes={scopes} onScopes={setScopes} requireApproval={requireApproval} onRequireApproval={setRequireApproval} />
			<div className='mt-2 flex gap-2'>
				<button
					type='button'
					onClick={() =>
						approveClient.mutate(
							{ clientId: props.client.id, max_scopes: scopes, require_approval: requireApproval },
							{ onSuccess: () => toast.success(t('External client approved')) }
						)
					}
					disabled={approveClient.isPending || scopes.length === 0}
					className={primaryButtonClass}
				>
					{t('Approve')}
				</button>
				<button
					type='button'
					onClick={() => rejectClient.mutate(props.client.id, { onSuccess: () => toast.success(t('External client rejected')) })}
					disabled={rejectClient.isPending}
					className={buttonClass}
				>
					{t('Reject')}
				</button>
			</div>
		</li>
	);
}

function SetupRow(props: { done: boolean; label: string; hint: string; href?: string; hrefLabel?: string }) {
	return (
		<li className='flex items-start gap-2'>
			<span
				className={`mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded-full ${props.done ? 'bg-green-100 text-green-700' : 'bg-amber-100 text-amber-700'}`}
			>
				{props.done ? <CheckIcon aria-hidden className='h-3 w-3' /> : <XMarkIcon aria-hidden className='h-3 w-3' />}
			</span>
			<div className='min-w-0 text-sm'>
				<p className='font-medium text-gray-800'>{props.label}</p>
				<p className='text-xs text-gray-500'>
					{props.hint}
					{props.href ? (
						<>
							{' · '}
							<Link href={props.href} className='underline'>
								{props.hrefLabel}
							</Link>
						</>
					) : null}
				</p>
			</div>
		</li>
	);
}

export function AgentsSettingsTab(props: { workspaceId: string; currentUserId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();

	const { data: policyResponse, isPending: policyPending } = useGetAgentPolicyQuery(props.workspaceId);
	const { data: clientsResponse } = useGetExternalClientsQuery(props.workspaceId);
	const { data: agentsResponse, isPending: agentsPending } = useGetAgentsQuery(props.workspaceId);
	const updatePolicy = useUpdateAgentPolicyMutation(props.workspaceId);

	const policy = policyResponse?.data;
	const clients = clientsResponse?.data;
	const myAgent = (agentsResponse?.data ?? []).find((item) => item.owner_id === props.currentUserId && item.kind === 'builtin');
	// the setup card is only useful while something is missing; once everything is set up it is noise
	const setupComplete = !!policy?.enabled && policy.pool_limit > 0 && !agentsPending && !!myAgent;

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
			},
			{ onSuccess: () => toast.success(t('Agent settings saved')) }
		);
	}

	return (
		<div className='flex max-w-3xl flex-col gap-6'>
			{policy && !setupComplete ? (
				<section className='rounded-lg border border-gray-200 p-3'>
					<h2 className='text-lg font-semibold text-gray-900'>{t('Agent setup')}</h2>
					<p className='mt-1 text-sm text-gray-600'>{t('What still keeps the agent from answering.')}</p>
					<ul className='mt-3 flex flex-col gap-2'>
						<SetupRow done={policy.enabled} label={t('Agents enabled')} hint={t('Turn this on below.')} />
						<SetupRow done={policy.pool_limit > 0} label={t('Workspace credit pool set')} hint={t('An empty pool blocks every run.')} />
						<SetupRow
							done={!!myAgent}
							label={t('Your agent exists')}
							hint={t('Open the agent once from the header and it is created for you.')}
							href={`/app/${props.workspaceId}`}
							hrefLabel={t('Open workspace')}
						/>
					</ul>
					<p className='mt-2 text-xs text-gray-500'>
						{t('Members spend from their allowance inside the pool.')}{' '}
						<Link href={`/app/${props.workspaceId}/usage`} className='underline'>
							{t('Manage allowances')}
						</Link>
					</p>
				</section>
			) : null}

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

						<div className='@vsm:grid-cols-2 grid gap-3'>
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
						<AllowedClientRow key={client.client_id} workspaceId={props.workspaceId} client={client} />
					))}
				</ul>
			</section>

			<section>
				<h2 className='text-lg font-semibold text-gray-900'>{t('Pending registrations')}</h2>
				<p className='mt-1 text-sm text-gray-600'>{t('Clients that asked to connect with this workspace.')}</p>

				{clients && clients.pending.length === 0 ? <p className='mt-3 text-sm text-gray-500'>{t('No pending registrations.')}</p> : null}

				<ul className='mt-3 flex flex-col gap-2'>
					{(clients?.pending ?? []).map((client) => (
						<PendingClientRow key={client.id} workspaceId={props.workspaceId} client={client} />
					))}
				</ul>
			</section>
		</div>
	);
}
