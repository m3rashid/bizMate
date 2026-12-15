'use client';

import { apiClient, getApiErrorMessage } from '../config';
import { ExportTableFields } from '@/api/generated/contracts';
import { ApiResponse } from '@/utils/types';
import { useMutation, useQuery } from '@tanstack/react-query';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export function useGetExportTableFieldsQuery(tableName: string, workspaceId: string, formId?: string) {
	return useQuery({
		// a bare table name collides across forms and workspaces
		queryKey: [tableName, workspaceId, formId],
		queryFn: () =>
			apiClient<ApiResponse<ExportTableFields>>(`/${workspaceId}/export/table-fields`, {
				method: 'POST',
				data: { tableName, ...(formId ? { formId } : {}) },
			}),
	});
}

export function useExportTableMutation(
	tableName: string,
	workspaceId: string,
	result: ApiResponse<ExportTableFields> | null | undefined,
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
