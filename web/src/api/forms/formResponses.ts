'use client';

import { apiClient } from '@/api/config';
import { queryKeys } from '@/api/queryKeys';
import { parseFormResponses } from '@/components/apps/forms/designer/parseFormResponses';
import { ApiResponse, Form } from '@/utils/types';
import { useQuery } from '@tanstack/react-query';

export function useGetFormResponseQuery(
	workspaceId: string,
	formId: string,
	page: number,
	formRes: ApiResponse<Form> | null | undefined,
	t: (key: string) => string
) {
	return useQuery({
		enabled: !!formRes,
		queryKey: [queryKeys.formResponses, workspaceId, formId, page],
		select: (data) => parseFormResponses(formRes?.data!, data.data, t),
		queryFn: () => apiClient(`/${workspaceId}/forms/response/${formId}/all?page=${page}&limit=10`),
		staleTime: 0,
		refetchOnMount: 'always',
		refetchOnWindowFocus: true,
	});
}
