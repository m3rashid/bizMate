'use client';

import {
	useApproveConnectionMutation,
	useGetConnectionsQuery,
	useGetExternalClientsQuery,
	useRevokeConnectionMutation,
} from '@/api/agents/client';
import { EmptyState } from '@/components/lib/emptyState';
import { usePermission } from '@/hooks/permission';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { PERMISSION_READ, PERMISSION_UPDATE } from '@/utils/constants';
import { cn } from '@/utils/helpers';
import Link from '@/compat/link';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

export function ConnectionsView(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const { data, isPending } = useGetConnectionsQuery(props.workspaceId);
	const { data: clientsData } = useGetExternalClientsQuery(props.workspaceId);
	const revoke = useRevokeConnectionMutation(props.workspaceId);
	const approve = useApproveConnectionMutation(props.workspaceId);
	const mcpUrl = clientsData?.data.mcp_url;

	if (!hasPermission('agent', PERMISSION_READ)) return <UnAuthorizedPage />;

	const connections = data?.data ?? [];

	return (
		<div className='flex flex-col gap-4'>
			<div>
				<h1 className='text-2xl leading-6 font-semibold text-gray-900'>{t('Connections')}</h1>
				<p className='mt-2 text-sm text-gray-700'>{t('External agents you connect will appear here.')}</p>
			</div>

			<div className='rounded-lg border border-gray-200 p-3 text-sm'>
				<p className='font-medium text-gray-900'>{t('Connect an MCP client')}</p>
				<p className='mt-1 text-xs text-gray-500'>
					{t('In Claude, Cursor or any MCP client, add the server URL below and sign in on the consent screen.')}
				</p>
				{mcpUrl ? <code className='mt-2 block truncate rounded bg-gray-100 px-2 py-1 text-xs text-gray-800'>{mcpUrl}</code> : null}
				<p className='mt-1 text-xs text-gray-500'>
					{t('Clients must be allowed in')}{' '}
					<Link href={`/app/${props.workspaceId}/admin?tab=agents`} className='underline'>
						{t('Workspace Settings')}
					</Link>
					.
				</p>
			</div>

			{isPending ? <p className='text-sm text-gray-500'>{t('Loading')}…</p> : null}

			{!isPending && connections.length === 0 ? <EmptyState title={t('No connections yet')} /> : null}

			<ul className='flex flex-col gap-2'>
				{connections.map((connection) => (
					<li key={connection.id} className='flex flex-wrap items-center justify-between gap-2 rounded-lg border border-gray-200 p-3'>
						<div className='min-w-0'>
							<p className='text-sm font-medium text-gray-900'>{connection.client_name || connection.client_id}</p>
							<p className='mt-1 text-xs text-gray-500'>
								{connection.scopes.join(', ') || '-'} ·{' '}
								{connection.last_used_at ? new Date(connection.last_used_at).toLocaleString() : t('Never used')} · {connection.tool_call_count}{' '}
								{t('tool calls')}
							</p>
						</div>
						<div className='flex items-center gap-2'>
							<span
								className={cn(
									'rounded-full px-2 py-0.5 text-[11px] font-semibold',
									connection.status === 'active' ? 'bg-green-50 text-green-700' : 'bg-gray-100 text-gray-600'
								)}
							>
								{connection.status === 'active' ? t('Active') : connection.status === 'suspended' ? t('Pending approval') : t('Revoked')}
							</span>
							{connection.status === 'suspended' && hasPermission('agent', PERMISSION_UPDATE) ? (
								<button
									type='button'
									disabled={approve.isPending}
									onClick={() =>
										approve.mutate(connection.id, {
											onSuccess: () => toast.success(t('Connection approved')),
										})
									}
									className='cursor-pointer rounded-md bg-gray-900 px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-gray-700 disabled:cursor-not-allowed disabled:opacity-50'
								>
									{t('Approve')}
								</button>
							) : null}
							{connection.status === 'active' ? (
								<button
									type='button'
									disabled={revoke.isPending}
									onClick={() =>
										revoke.mutate(connection.id, {
											onSuccess: () => toast.success(t('Connection revoked')),
										})
									}
									className='cursor-pointer rounded-md border border-gray-300 px-2.5 py-1.5 text-xs font-semibold text-gray-700 hover:bg-gray-50 disabled:cursor-not-allowed disabled:opacity-50'
								>
									{t('Revoke')}
								</button>
							) : null}
						</div>
					</li>
				))}
			</ul>
		</div>
	);
}
