import { Header } from '@/components/home/header';
import { WorkspaceAccent } from '@/components/home/workspaceAccent';
import { cn } from '@/utils/helpers';
import { PropsWithChildren } from 'react';

export type PageContainerProps = PropsWithChildren<{ workspaceId?: string; bodyClassName?: string; currentPage?: 'account' | 'workspacePicker' }>;
export function PageContainer(props: PageContainerProps) {
	const content = (
		<>
			<Header workspaceId={props.workspaceId} currentPage={props.currentPage} />
			<main className={cn('h-[calc(100vh-48px)] overflow-y-auto bg-white px-3 py-2 sm:px-6 sm:py-4', props.bodyClassName)}>{props.children}</main>
		</>
	);

	if (!props.workspaceId) return content;
	return <WorkspaceAccent workspaceId={props.workspaceId}>{content}</WorkspaceAccent>;
}
