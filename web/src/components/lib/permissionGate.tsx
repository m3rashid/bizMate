'use client';

import { PageLoader } from '@/components/lib/loaders';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { usePermission } from '@/hooks/permission';
import { PermissionLevel, PermissionObjectType } from '@/utils/types';
import { PropsWithChildren, ReactNode } from 'react';

// Client-side mirror of the old server permission checks; the API still enforces every request.
export function PermissionGate(
	props: PropsWithChildren<{ objectType: PermissionObjectType; level: PermissionLevel; objectId?: string; fallback?: ReactNode }>,
) {
	const { permissions, hasPermission } = usePermission();

	if (!permissions) return <PageLoader />;
	if (!hasPermission(props.objectType, props.level, props.objectId)) return props.fallback ?? <UnAuthorizedPage />;
	return <>{props.children}</>;
}
