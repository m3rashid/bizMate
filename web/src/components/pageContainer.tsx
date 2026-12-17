import { getUserFromCookie } from '@/actions/auth';
import { AgentShell } from '@/components/apps/agents/agentShell';
import { Header } from '@/components/home/header';
import { WorkspaceAccent } from '@/components/home/workspaceAccent';
import { cn } from '@/utils/helpers';
import { PropsWithChildren } from 'react';

export type PageContainerProps = PropsWithChildren<{ workspaceId?: string; bodyClassName?: string; currentPage?: 'account' | 'workspacePicker' }>;
export async function PageContainer(props: PageContainerProps) {
	const user = props.workspaceId ? await getUserFromCookie() : null;

	const content =
		props.workspaceId && user ? (
			<AgentShell
				workspaceId={props.workspaceId}
				userId={user.userId}
				header={<Header workspaceId={props.workspaceId} />}
				bodyClassName={props.bodyClassName}
			>
				{props.children}
			</AgentShell>
		) : (
			<>
				<Header workspaceId={props.workspaceId} currentPage={props.currentPage} />
				<main className={cn('@container h-[calc(100vh-48px)] overflow-y-auto bg-white px-3 py-2 @vsm:px-6 @vsm:py-4', props.bodyClassName)}>{props.children}</main>
			</>
		);

	if (!props.workspaceId) return content;
	return <WorkspaceAccent workspaceId={props.workspaceId}>{content}</WorkspaceAccent>;
}
