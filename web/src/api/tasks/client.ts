'use client';

import { apiClient, baseUrl } from '../config';
import { getQueryClient } from '../provider';
import { queryKeys } from '@/api/queryKeys';
import { ApiResponse, PaginationResponse, Task, TaskAssignee, TaskDetail, TaskLabel } from '@/utils/types';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

export type TaskFilters = {
	projectId?: string;
	status?: string;
	assigneeId?: string;
	labelId?: string;
	search?: string;
	dueFrom?: string;
	dueTo?: string;
	page?: number;
	limit?: number;
};

export function taskFilterParams(filters: TaskFilters): string {
	const params = new URLSearchParams();
	if (filters.projectId) params.set('project_id', filters.projectId);
	if (filters.status) params.set('status', filters.status);
	if (filters.assigneeId) params.set('assignee_id', filters.assigneeId);
	if (filters.labelId) params.set('label_id', filters.labelId);
	if (filters.search) params.set('search', filters.search);
	if (filters.dueFrom) params.set('due_from', filters.dueFrom);
	if (filters.dueTo) params.set('due_to', filters.dueTo);
	params.set('page', String(filters.page || 1));
	params.set('limit', String(filters.limit || 50));
	return params.toString();
}

export type TaskWriteBody = {
	title: string;
	description?: string;
	status?: string;
	priority?: number;
	due_date?: string | null;
	project_id?: string | null;
	assignees?: string[];
	label_ids?: string[];
	source_type?: string;
	source_id?: string;
};

export function useGetTasks(workspaceId: string, filters: TaskFilters) {
	return useQuery({
		queryKey: [queryKeys.tasks, workspaceId, filters],
		queryFn: () => apiClient<ApiResponse<PaginationResponse<Task>>>(`/${workspaceId}/tasks/all?${taskFilterParams(filters)}`),
		staleTime: 0,
		refetchOnMount: 'always',
	});
}

export function useGetTask(workspaceId: string, taskId?: string | null) {
	return useQuery({
		queryKey: [queryKeys.task, workspaceId, taskId],
		enabled: !!taskId,
		queryFn: () => apiClient<ApiResponse<TaskDetail>>(`/${workspaceId}/tasks/one/${taskId}`),
	});
}

export function useGetTaskLabels(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.taskLabels, workspaceId],
		queryFn: () => apiClient<ApiResponse<TaskLabel[]>>(`/${workspaceId}/tasks/labels/all`),
	});
}

export function useGetTaskMembers(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.taskMembers, workspaceId],
		queryFn: () => apiClient<ApiResponse<Pick<TaskAssignee, 'id' | 'name'>[]>>(`/${workspaceId}/tasks/meta/members`),
	});
}

export function useCreateTaskMutation(workspaceId: string, props: { onSuccess: (task: TaskDetail) => void }) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.tasks],
		mutationFn: (body: TaskWriteBody & { parent_id?: string }) =>
			apiClient<ApiResponse<TaskDetail>>(`/${workspaceId}/tasks/create`, { method: 'POST', data: body }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Task created successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.tasks] });
				// project progress is derived from its tasks
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.projects] });
				// a subtask changes its parent's detail too
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.task] });
				props.onSuccess(data.data);
			} else toast.error(data?.message || t('Could not create the task'));
		},
	});
}

export function useUpdateTaskMutation(workspaceId: string, props: { onSuccess: (task: TaskDetail) => void }) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.tasks],
		mutationFn: (body: TaskWriteBody & { id: string }) =>
			apiClient<ApiResponse<TaskDetail>>(`/${workspaceId}/tasks/update`, { method: 'POST', data: body }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Task updated successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.tasks] });
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.projects] });
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.task, workspaceId, data.data.id] });
				props.onSuccess(data.data);
			} else toast.error(data?.message || t('Could not update the task'));
		},
	});
}

export function useUpdateTaskStatusMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.tasks],
		mutationFn: (body: { id: string; status: string }) =>
			apiClient(`/${workspaceId}/tasks/${body.id}/status`, { method: 'POST', data: { status: body.status } }),
		onSuccess: (data) => {
			if (data?.success) {
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.tasks] });
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.projects] });
			} else toast.error(data?.message || t('Could not update the task'));
		},
	});
}

export function useDeleteTaskMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.tasks],
		mutationFn: (taskId: string) => apiClient(`/${workspaceId}/tasks/delete/${taskId}`, { method: 'POST' }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Task deleted successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.tasks] });
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.projects] });
			} else toast.error(data?.message || t('Could not delete the task'));
		},
	});
}

export function useCreateTaskLabelMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.taskLabels],
		mutationFn: (body: { name: string; color?: string }) => apiClient(`/${workspaceId}/tasks/labels/create`, { method: 'POST', data: body }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Label created successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.taskLabels, workspaceId] });
			} else toast.error(data?.message || t('Could not create the label'));
		},
	});
}

export function useDeleteTaskLabelMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.taskLabels],
		mutationFn: (id: string) => apiClient(`/${workspaceId}/tasks/labels/delete`, { method: 'POST', data: { id } }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Label deleted successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.taskLabels, workspaceId] });
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.tasks] });
			} else toast.error(data?.message || t('Could not delete the label'));
		},
	});
}

export function useAddTaskCommentMutation(workspaceId: string, taskId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (body: string) => apiClient(`/${workspaceId}/tasks/${taskId}/comments`, { method: 'POST', data: { body } }),
		onSuccess: (data) => {
			if (data?.success) getQueryClient().invalidateQueries({ queryKey: [queryKeys.task, workspaceId, taskId] });
			else toast.error(data?.message || t('Could not add the comment'));
		},
	});
}

export function useDeleteTaskCommentMutation(workspaceId: string, taskId: string) {
	return useMutation({
		mutationFn: (commentId: string) => apiClient(`/${workspaceId}/tasks/${taskId}/comments/${commentId}/delete`, { method: 'POST' }),
		onSuccess: () => getQueryClient().invalidateQueries({ queryKey: [queryKeys.task, workspaceId, taskId] }),
	});
}

export function useAddChecklistItemMutation(workspaceId: string, taskId: string) {
	return useMutation({
		mutationFn: (body: { text: string; position?: number }) => apiClient(`/${workspaceId}/tasks/${taskId}/checklist`, { method: 'POST', data: body }),
		onSuccess: () => getQueryClient().invalidateQueries({ queryKey: [queryKeys.task, workspaceId, taskId] }),
	});
}

export function useUpdateChecklistItemMutation(workspaceId: string, taskId: string) {
	return useMutation({
		mutationFn: (body: { id: string; text: string; done: boolean; position?: number }) =>
			apiClient(`/${workspaceId}/tasks/${taskId}/checklist/${body.id}/update`, {
				method: 'POST',
				data: { text: body.text, done: body.done, position: body.position || 0 },
			}),
		onSuccess: () => getQueryClient().invalidateQueries({ queryKey: [queryKeys.task, workspaceId, taskId] }),
	});
}

export function useDeleteChecklistItemMutation(workspaceId: string, taskId: string) {
	return useMutation({
		mutationFn: (itemId: string) => apiClient(`/${workspaceId}/tasks/${taskId}/checklist/${itemId}/delete`, { method: 'POST' }),
		onSuccess: () => getQueryClient().invalidateQueries({ queryKey: [queryKeys.task, workspaceId, taskId] }),
	});
}

export async function uploadTaskAttachment(workspaceId: string, taskId: string, file: File) {
	const contentType = file.type || 'application/octet-stream';
	const presign = await apiClient<ApiResponse<{ asset_id: string; upload_url: string; headers: Record<string, string> }>>(
		`/${workspaceId}/tasks/${taskId}/attachments/upload-url`,
		{ method: 'POST', data: { name: file.name, content_type: contentType, size: file.size } }
	);
	if (!presign?.success || !presign.data?.upload_url) throw new Error(presign?.message || 'File upload failed');

	const upload = await fetch(presign.data.upload_url, {
		method: 'PUT',
		headers: presign.data.headers,
		body: file,
		credentials: 'omit',
	});
	if (!upload.ok) throw new Error('File upload failed');

	const res = await apiClient<ApiResponse<unknown>>(`/${workspaceId}/tasks/${taskId}/attachments`, {
		method: 'POST',
		data: { asset_id: presign.data.asset_id },
	});
	if (!res?.success) throw new Error(res?.message || 'File upload failed');
	return res.data;
}

export function useDeleteTaskAttachmentMutation(workspaceId: string, taskId: string) {
	return useMutation({
		mutationFn: (attachmentId: string) => apiClient(`/${workspaceId}/tasks/${taskId}/attachments/${attachmentId}/delete`, { method: 'POST' }),
		onSuccess: () => getQueryClient().invalidateQueries({ queryKey: [queryKeys.task, workspaceId, taskId] }),
	});
}

// the API redirects to a short-lived S3 URL, so a normal navigation works
export function downloadTaskAttachment(workspaceId: string, taskId: string, attachmentId: string) {
	window.open(`${baseUrl}/${workspaceId}/tasks/${taskId}/attachments/${attachmentId}/download`, '_blank', 'noopener');
}

export type SavedTaskView = {
	id: string;
	workspace_id: string;
	user_id: string;
	name: string;
	filters: string;
	created_at: string;
};

export function useGetTaskSavedViews(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.task, workspaceId, 'saved-views'],
		queryFn: () => apiClient<ApiResponse<SavedTaskView[]>>(`/${workspaceId}/tasks/views/all`),
	});
}

export function useCreateTaskSavedViewMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (body: { name: string; filters: string }) => apiClient(`/${workspaceId}/tasks/views/create`, { method: 'POST', data: body }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Saved view created successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.task, workspaceId, 'saved-views'] });
			} else toast.error(data?.message || t('Could not save the view'));
		},
	});
}

export function useDeleteTaskSavedViewMutation(workspaceId: string) {
	return useMutation({
		mutationFn: (id: string) => apiClient(`/${workspaceId}/tasks/views/delete`, { method: 'POST', data: { id } }),
		onSuccess: () => getQueryClient().invalidateQueries({ queryKey: [queryKeys.task, workspaceId, 'saved-views'] }),
	});
}

export function useBulkUpdateTasksMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (body: {
			ids: string[];
			action: 'status' | 'priority' | 'project';
			status?: string;
			priority?: number;
			project_id?: string | null;
		}) => apiClient(`/${workspaceId}/tasks/bulk`, { method: 'POST', data: body }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Tasks updated successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.tasks] });
			} else toast.error(data?.message || t('Could not update the tasks'));
		},
	});
}

export function useBulkDeleteTasksMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (ids: string[]) => apiClient(`/${workspaceId}/tasks/bulk-delete`, { method: 'POST', data: { ids } }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Tasks deleted successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.tasks] });
			} else toast.error(data?.message || t('Could not delete the tasks'));
		},
	});
}

export async function exportTasksCsv(workspaceId: string) {
	return apiClient(`/${workspaceId}/tasks/export`, undefined, { downloadableContent: { fileName: 'tasks.csv' } });
}

export function useImportTasksMutation(workspaceId: string, props: { onSuccess: () => void }) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (csv: string) =>
			apiClient<ApiResponse<{ imported: number; skipped: number }>>(`/${workspaceId}/tasks/import`, { method: 'POST', data: { csv } }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message);
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.tasks] });
				props.onSuccess();
			} else toast.error(data?.message || t('Could not import the tasks'));
		},
	});
}
