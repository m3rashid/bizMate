import { useCurrentUser } from '@/api/session';
import { AgentShell } from '@/components/apps/agents/agentShell';
import { Header } from '@/components/home/header';
import { WorkspaceAccent } from '@/components/home/workspaceAccent';
import { cn } from '@/utils/helpers';
import { PropsWithChildren } from 'react';

export type PageContainerProps = PropsWithChildren<{ workspaceId?: string; bodyClassName?: string; currentPage?: 'account' | 'workspacePicker' }>;

export function PageContainer(props: PageContainerProps) {
	if (!props.workspaceId) {
		return (
			<>
				<Header currentPage={props.currentPage} />
				<main className={cn('@container h-[calc(100vh-48px)] overflow-y-auto bg-white px-3 py-2 @vsm:px-6 @vsm:py-4', props.bodyClassName)}>
					{props.children}
				</main>
			</>
		);
	}
	return (
		<WorkspaceAccent workspaceId={props.workspaceId}>
			<WorkspaceShell workspaceId={props.workspaceId} bodyClassName={props.bodyClassName}>
				{props.children}
			</WorkspaceShell>
		</WorkspaceAccent>
	);
}

function WorkspaceShell(props: PropsWithChildren<{ workspaceId: string; bodyClassName?: string }>) {
	// the /app guard has already loaded this query, so it resolves synchronously here
	const { data } = useCurrentUser();
	const user = data?.data;

	if (user) {
		return (
			<AgentShell workspaceId={props.workspaceId} userId={user.id} header={<Header workspaceId={props.workspaceId} />} bodyClassName={props.bodyClassName}>
				{props.children}
			</AgentShell>
		);
	}

	return (
		<>
			<Header workspaceId={props.workspaceId} />
			<main className={cn('@container h-[calc(100vh-48px)] overflow-y-auto bg-white px-3 py-2 @vsm:px-6 @vsm:py-4', props.bodyClassName)}>
				{props.children}
			</main>
		</>
	);
}
