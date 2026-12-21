
import { cn } from '@/utils/helpers';
import { lazyComponent } from '@/components/lib/lazy';
import { PropsWithChildren, ReactNode } from 'react';
import { AgentSurfaceProvider, useAgentSurface } from './agentSurfaceProvider';

// the panel is only needed once opened; the command bar stays eager
const AgentPanel = lazyComponent(() => import('./agentPanel').then((mod) => ({ default: mod.AgentPanel })));

function AgentPanelSlot(props: { workspaceId: string }) {
	const { open, canUseAgent } = useAgentSurface();
	if (!open || !canUseAgent) return null;
	return <AgentPanel workspaceId={props.workspaceId} />;
}

// Owns the agent provider around header and page so the panel can sit beside
// the content instead of over it. Header and children stay server-rendered.
export function AgentShell(props: PropsWithChildren<{ workspaceId: string; userId: string; header: ReactNode; bodyClassName?: string }>) {
	return (
		<AgentSurfaceProvider workspaceId={props.workspaceId} userId={props.userId}>
			{props.header}
			<div className='@container flex h-[calc(100vh-48px)] min-h-0'>
				<main className={cn('@container min-w-0 flex-1 overflow-y-auto bg-white px-3 py-2 @vsm:px-6 @vsm:py-4', props.bodyClassName)}>
					{props.children}
				</main>
				<AgentPanelSlot workspaceId={props.workspaceId} />
			</div>
		</AgentSurfaceProvider>
	);
}
