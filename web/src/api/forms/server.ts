import { serverApiClient } from '@/api/serverConfig';
import { queryKeys } from '@/api/queryKeys';
import { Analysis } from '@/components/apps/forms/designer/analyticsCard';
import { ApiResponse, Form } from '@/utils/types';
import { QueryClient } from '@tanstack/react-query';

export function getSingleFormById(workspaceId: string, formId: string, sessionCookie?: string) {
	return () =>
		serverApiClient<ApiResponse<Form>>(
			`/${workspaceId}/forms/one/${formId}`,
			sessionCookie ? { headers: { Authorization: sessionCookie } } : undefined
		);
}

export async function perfetchSingleFormById(queryClient: QueryClient, workspaceId: string, formId: string, sessionCookie?: string) {
	const queryKey = [queryKeys.singleForm, workspaceId, formId];
	try {
		await queryClient.fetchQuery({
			queryKey,
			queryFn: getSingleFormById(workspaceId, formId, sessionCookie),
			retry: false,
		});
		return true;
	} catch {
		queryClient.removeQueries({ queryKey });
		return false;
	}
}

export function getFormAnalyticsByFormId(workspaceId: string, formId: string, sessionCookie: string) {
	return () =>
		serverApiClient<ApiResponse<{ title: string; description: string; analysis: Analysis[] }>>(`/${workspaceId}/forms/analysis/${formId}`, {
			headers: { Authorization: sessionCookie },
		});
}

export async function perfetchFormAnalytics(queryClient: QueryClient, workspaceId: string, formId: string, sessionCookie?: string) {
	if (!sessionCookie) return false;
	// must match useGetFormAnalyticsByFormId, or the dehydrated entry is never read
	const queryKey = [queryKeys.formAnalytics, workspaceId, formId];
	try {
		await queryClient.fetchQuery({
			queryKey,
			queryFn: getFormAnalyticsByFormId(workspaceId, formId, sessionCookie),
			retry: false,
		});
		return true;
	} catch {
		queryClient.removeQueries({ queryKey });
		return false;
	}
}
