'use client';

import { useGetWorkspaceListQuery } from '@/api/workspaces/client';
import { CSSProperties, PropsWithChildren } from 'react';

const hexColor = /^#[0-9a-f]{6}$/i;

// exposes the workspace color as a CSS variable for workspace-scoped accents;
// anything outside a workspace keeps the brand violet fallback
export function WorkspaceAccent(props: PropsWithChildren<{ workspaceId: string }>) {
	const { data } = useGetWorkspaceListQuery();
	const color = data?.data.find((workspace) => workspace.id === props.workspaceId)?.color;
	const style = color && hexColor.test(color) ? ({ '--workspace-color': color } as CSSProperties) : undefined;

	return <div style={style}>{props.children}</div>;
}

export function WorkspaceBadge(props: { workspaceId: string }) {
	const { data } = useGetWorkspaceListQuery();
	const workspace = data?.data.find((item) => item.id === props.workspaceId);
	if (!workspace) return null;

	return (
		<div className='flex min-w-0 items-center gap-1.5'>
			<span aria-hidden className='h-2.5 w-2.5 shrink-0 rounded-full bg-workspace ring-1 ring-inset ring-black/10' />
			<span className='truncate text-sm font-semibold'>{workspace.name}</span>
		</div>
	);
}
