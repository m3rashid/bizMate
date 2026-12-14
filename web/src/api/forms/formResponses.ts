'use client';

import { apiClient } from '@/api/config';
import { getQueryClient } from '@/api/provider';
import { queryKeys } from '@/api/queryKeys';
import { WorkspaceMember } from '@/api/workspaces/members';
import { parseFormResponses } from '@/components/apps/forms/designer/parseFormResponses';
import { ApiResponse, Form, FormResponse, FormResponseNote } from '@/utils/types';
import { useMutation, useQuery } from '@tanstack/react-query';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export type FormResponsesFilters = { search?: string; from?: string; to?: string; status?: string; assignee?: string };

export function useGetFormResponseQuery(
	workspaceId: string,
	formId: string,
	page: number,
	formRes: ApiResponse<Form> | null | undefined,
	members: WorkspaceMember[],
	t: (key: string) => string,
	formatDateTime: (value: Date | string | number, options?: { time?: boolean; year?: boolean }) => string,
	filters: FormResponsesFilters = {}
) {
	const params = new URLSearchParams({ page: String(page), limit: '10' });
	if (filters.search) params.set('search', filters.search);
	if (filters.from) params.set('from', filters.from);
	if (filters.to) params.set('to', filters.to);
	if (filters.status) params.set('status', filters.status);
	if (filters.assignee) params.set('assignee', filters.assignee);

	return useQuery({
		enabled: !!formRes,
		queryKey: [
			queryKeys.formResponses,
			workspaceId,
			formId,
			page,
			filters.search ?? '',
			filters.from ?? '',
			filters.to ?? '',
			filters.status ?? '',
			filters.assignee ?? '',
		],
		// oxlint-disable-next-line typescript/no-non-null-asserted-optional-chain
		select: (data) => parseFormResponses(formRes?.data!, data.data, members, t, formatDateTime),
		queryFn: () => apiClient(`/${workspaceId}/forms/response/${formId}/all?${params.toString()}`),
		staleTime: 0,
		refetchOnMount: 'always',
		refetchOnWindowFocus: true,
	});
}

export function useGetSingleFormResponseQuery(workspaceId: string, formId: string, responseId: string | null) {
	return useQuery({
		enabled: !!responseId,
		queryKey: [queryKeys.formResponses, workspaceId, formId, responseId],
		queryFn: () => apiClient<ApiResponse<FormResponse>>(`/${workspaceId}/forms/response/${formId}/${responseId}`),
	});
}

export function useDeleteFormResponseMutation(workspaceId: string, formId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (responseId: string) => apiClient(`/${workspaceId}/forms/response/${formId}/${responseId}/delete`, { method: 'POST' }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Response deleted successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.formResponses] });
			} else toast.error(data.message || t('Could not delete the response'));
		},
	});
}

export function useUpdateFormResponseMutation(workspaceId: string, formId: string, responseId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (data: { status?: string; assignee_id?: string }) =>
			apiClient(`/${workspaceId}/forms/response/${formId}/${responseId}/update`, { method: 'POST', data }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Form response updated successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.formResponses] });
			} else toast.error(data.message || t('Could not update the response'));
		},
	});
}

export function useAddFormResponseNoteMutation(workspaceId: string, formId: string, responseId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (note: string) =>
			apiClient<ApiResponse<FormResponseNote>>(`/${workspaceId}/forms/response/${formId}/${responseId}/notes`, { method: 'POST', data: { note } }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Note added successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.formResponses, workspaceId, formId, responseId] });
			} else toast.error(data.message || t('Could not add the note'));
		},
	});
}

export function useDeleteFormResponseNoteMutation(workspaceId: string, formId: string, responseId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (noteId: string) => apiClient(`/${workspaceId}/forms/response/${formId}/${responseId}/notes/${noteId}/delete`, { method: 'POST' }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Note deleted successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.formResponses, workspaceId, formId, responseId] });
			} else toast.error(data.message || t('Could not delete the note'));
		},
	});
}

export function useExportFormResponseMutation(workspaceId: string, formId: string, responseId: string, fields: string[]) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: () =>
			apiClient(
				`/${workspaceId}/export/table`,
				{ method: 'POST', data: { tableName: 'form_response_table', formId, responseId, fields, format: 'csv' } },
				{ downloadableContent: { fileName: `response-${responseId}.csv` } }
			),
		onError: () => toast.error(t('Could not export the response')),
	});
}
