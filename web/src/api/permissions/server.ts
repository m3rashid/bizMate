import { serverApiClient } from '../serverConfig';
import { queryKeys } from '../queryKeys';
import { ApiResponse, Role, RolePermission } from '@/utils/types';
import { QueryClient } from '@tanstack/react-query';

export function getAllUserPermissions(workspaceId: string, sessionCookie: string) {
	return () => serverApiClient<ApiResponse<RolePermission[]>>(`/${workspaceId}/permissions/all`, { headers: { Authorization: sessionCookie } });
}

export function prefetchUserPermissions(queryClient: QueryClient, sessionCookie?: string, workspaceId?: string) {
	if (!workspaceId || !sessionCookie) return;
	return queryClient.prefetchQuery({
		// must match useGetUserPermissions exactly, or the hydrated data is never read
		// and permission-gated pages render "Unauthorized" until the client fetch lands
		queryKey: [queryKeys.permissions, workspaceId],
		queryFn: getAllUserPermissions(workspaceId, sessionCookie),
	});
}

export function prefetchRoleById(queryClient: QueryClient, workspaceId: string, roleId: string, sessionCookie?: string) {
	if (!sessionCookie) return;
	return queryClient.prefetchQuery({
		queryKey: [queryKeys.roles, roleId],
		queryFn: () =>
			serverApiClient<ApiResponse<Role>>(`/${workspaceId}/permissions/roles/one/${roleId}`, { headers: { Authorization: sessionCookie } }),
	});
}

export async function getUserPermissionsOnServer(queryClient: QueryClient, workspaceId: string, sessionCookie?: string) {
	const res = await serverApiClient<ApiResponse<RolePermission[]>>(`/${workspaceId}/permissions/all`, { headers: { Authorization: sessionCookie } });
	queryClient.setQueryData([queryKeys.permissions, workspaceId], res);
	return res;
}
