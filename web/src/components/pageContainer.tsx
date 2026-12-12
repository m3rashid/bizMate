import { Header } from '@/components/home/header';
import { cn } from '@/utils/helpers';
import { PropsWithChildren } from 'react';

export type PageContainerProps = PropsWithChildren<{ workspaceId?: string; bodyClassName?: string; hideGotoApp?: boolean }>;
export function PageContainer(props: PageContainerProps) {
	return (
		<>
			<Header workspaceId={props.workspaceId} hideGotoApp={props.hideGotoApp} />
			<main className={cn('h-[calc(100vh-48px)] overflow-y-auto bg-white px-3 py-2 sm:px-6 sm:py-4', props.bodyClassName)}>{props.children}</main>
		</>
	);
}
