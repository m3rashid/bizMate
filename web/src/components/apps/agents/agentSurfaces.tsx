'use client';

import dynamic from 'next/dynamic';
import { AgentSurfaceProvider } from './agentSurfaceProvider';
import { CommandBar } from './commandBar';

// the panel is only needed once opened; the command bar stays eager
const AgentPanel = dynamic(() => import('./agentPanel').then((mod) => mod.AgentPanel), { ssr: false });

// AgentSurfaces is self-contained so it can be dropped into the shared header:
// the command bar works with no agent, and the panel only appears with access.
export function AgentSurfaces(props: { workspaceId: string; userId: string }) {
	return (
		<AgentSurfaceProvider workspaceId={props.workspaceId} userId={props.userId}>
			<CommandBar workspaceId={props.workspaceId} />
			<AgentPanel workspaceId={props.workspaceId} />
		</AgentSurfaceProvider>
	);
}
