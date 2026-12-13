'use client';

import { apiClient } from '../config';
import { getQueryClient } from '../provider';
import { queryKeys } from '@/api/queryKeys';
import { Analysis } from '@/components/apps/forms/designer/analyticsCard';
import { ApiResponse, Form, FormResponse } from '@/utils/types';
import { useMutation, useQuery } from '@tanstack/react-query';
import { RefObject } from 'react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export function useGetSingleFormById(workspaceId: string, formId: string, enabled = true) {
	return useQuery({
		queryKey: [queryKeys.singleForm, workspaceId, formId],
		queryFn: () => apiClient<ApiResponse<Form>>(`/${workspaceId}/forms/one/${formId}`),
		enabled,
	});
}

export type AssetUpload = { asset_id: string; upload_url: string; headers: Record<string, string> };

// asks for a presigned URL, uploads the bytes straight to S3 and resolves to
// the asset id stored in the answer
export async function uploadFormFile(workspaceId: string, formId: string, file: File): Promise<string> {
	const contentType = file.type || 'application/octet-stream';
	const presign = await apiClient<ApiResponse<AssetUpload>>(`/${workspaceId}/forms/${formId}/upload-url`, {
		method: 'POST',
		data: { name: file.name, content_type: contentType, size: file.size },
	});
	if (!presign?.success || !presign.data?.upload_url) throw new Error(presign?.message || 'File upload failed');

	const upload = await fetch(presign.data.upload_url, {
		method: 'PUT',
		headers: presign.data.headers,
		body: file,
		credentials: 'omit',
	});
	if (!upload.ok) throw new Error('File upload failed');
	return presign.data.asset_id;
}

export function useGetFormDraftQuery(workspaceId: string, formId: string, token: string) {
	return useQuery({
		queryKey: [queryKeys.formDraft, workspaceId, formId, token],
		enabled: !!token,
		staleTime: Infinity,
		queryFn: () =>
			apiClient<ApiResponse<Record<string, unknown> | null>>(`/${workspaceId}/forms/response/${formId}/draft?token=${encodeURIComponent(token)}`),
	});
}

export function useGetMyFormResponseQuery(workspaceId: string, formId: string) {
	return useQuery({
		queryKey: [queryKeys.myFormResponse, workspaceId, formId],
		staleTime: Infinity,
		queryFn: () => apiClient<ApiResponse<FormResponse | null>>(`/${workspaceId}/forms/response/${formId}/mine`),
	});
}

export async function saveFormDraft(workspaceId: string, formId: string, token: string, response: Record<string, unknown>) {
	return apiClient(`/${workspaceId}/forms/response/${formId}/draft`, { method: 'POST', data: { token, response } });
}

export async function deleteFormDraft(workspaceId: string, formId: string, token: string) {
	return apiClient(`/${workspaceId}/forms/response/${formId}/draft/delete?token=${encodeURIComponent(token)}`, { method: 'POST' });
}

export function useSubmitFormResponseMutation(workspaceId: string, formId: string, formRef: RefObject<HTMLFormElement>) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: ['sumitFormResponse'],
		mutationFn: (data: { response: Record<string, any>; draft_token?: string; _hp?: string }) =>
			apiClient(`/${workspaceId}/forms/response/${formId}/submit`, { method: 'POST', data: data }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Response submitted successfully'));
				formRef.current?.reset();
			} else toast.error(data.message || t('Unable to submit response, please try again'));
		},
	});
}

export type FormAnalyticsSummary = {
	views: number;
	responses: number;
	completion_rate: number | null;
	responses_over_time: { date: string; count: number }[];
	sources: Record<string, number>;
	devices: Record<string, number>;
	drop_off: { name: string; label: string; answered: number; dropped: number }[];
};

export function useGetFormAnalyticsByFormId(workspaceId: string, formId: string) {
	return useQuery({
		queryKey: [queryKeys.formAnalytics, workspaceId, formId],
		queryFn: () =>
			apiClient<ApiResponse<{ title: string; description: string; analysis: Analysis[]; summary: FormAnalyticsSummary }>>(
				`/${workspaceId}/forms/analysis/${formId}?timezone=${encodeURIComponent(Intl.DateTimeFormat().resolvedOptions().timeZone)}`
			),
	});
}

export function useDeleteFormMutation(formId: string, workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: ['deleteForm', formId],
		mutationFn: () => apiClient(`/${workspaceId}/forms/delete/${formId}`, { method: 'POST' }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Form deleted successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.forms] });
			} else toast.error(data.message || t('Failed to delete form'));
		},
		onError: () => {},
	});
}

export function useCreateFormMutation(workspaceId: string, props: { onSuccess: (data: any) => void }) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.forms],
		mutationFn: (form: Partial<Form>) => apiClient(`/${workspaceId}/forms/create`, { method: 'POST', data: form }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Form created successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.forms] });
				props.onSuccess(data);
			} else toast.error(data.message || t('An Error occured in creating form'));
		},
	});
}

export function useUpdateFormMutation(workspaceId: string, props: { onSuccess: () => void }) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.forms],
		mutationFn: (form: Partial<Form>) => apiClient(`/${workspaceId}/forms/update`, { method: 'POST', data: form }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Form updated successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.forms] });
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.singleForm] });
				props.onSuccess();
			} else toast.error(data.message || t('An Error occured in updating form'));
		},
	});
}

export function useUpdateFormBodyMutation(workspaceId: string, formId: string, props: { onSuccess?: () => void; silent?: boolean }) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.forms],
		mutationFn: async (data: any) => apiClient(`/${workspaceId}/forms/${formId}/update-form-body`, { method: 'POST', data: data }),
		onError: props.silent ? () => {} : undefined,
		onSuccess: (data, variables) => {
			if (data && data.success) {
				if (!props.silent) toast.success(data.message || t('Form updated successfully'));
				getQueryClient().setQueryData<ApiResponse<Form>>([queryKeys.singleForm, workspaceId, formId], (old) =>
					old ? { ...old, data: { ...old.data, ...variables } } : old
				);
				props.onSuccess?.();
			} else if (!props.silent) toast.error(data.message || t('An Error occured in updating form'));
		},
	});
}
