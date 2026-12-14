'use client';

import { apiClient, getApiErrorMessage } from '../config';
import { ApiResponse } from '@/utils/types';
import { useMutation, useQuery } from '@tanstack/react-query';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

type TableFieldsResponse = {
	fileNameWithoutExt: string;
	fields: Array<{ name: string; label: string }>;
};

export function useGetExportTableFieldsQuery(tableName: string, workspaceId: string, formId?: string) {
	return useQuery({
		queryKey: [tableName],
		queryFn: () =>
			apiClient<ApiResponse<TableFieldsResponse>>(`/${workspaceId}/export/table-fields`, {
				method: 'POST',
				data: { tableName, ...(formId ? { formId } : {}) },
			}),
	});
}

export function useExportTableMutation(
	tableName: string,
	workspaceId: string,
	result: ApiResponse<TableFieldsResponse> | null | undefined,
	props: { onSuccess: () => void; onError: () => void }
) {
	const { t } = useTranslation();
	return useMutation({
		onSuccess: props.onSuccess,
		onError: (error, _variables) => {
			props.onError();
			toast.error(getApiErrorMessage(error, t('An error occurred')));
		},
		mutationKey: [tableName],
		mutationFn: (data: any) =>
			apiClient(
				`/${workspaceId}/export/table`,
				{ method: 'POST', data: data },
				{
					downloadableContent: {
						// oxlint-disable-next-line no-constant-binary-expression
						fileName: `${result?.data.fileNameWithoutExt}.${data.format}` || `${tableName}.${data.format}`,
					},
				}
			),
	});
}
