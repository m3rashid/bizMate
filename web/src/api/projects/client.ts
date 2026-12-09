'use client';

import { apiClient } from '../config';
import { getQueryClient } from '../provider';
import { queryKeys } from '@/api/queryKeys';
import { ApiResponse, PaginationResponse, Project, ProjectDetail } from '@/utils/types';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

export type ProjectFilters = {
	status?: string;
	search?: string;
	page?: number;
	limit?: number;
};

export type ProjectWriteBody = {
	name: string;
	description?: string;
	status?: string;
	target_date?: string | null;
	members?: string[];
};

function projectFilterParams(filters: ProjectFilters): string {
	const params = new URLSearchParams();
	if (filters.status) params.set('status', filters.status);
	if (filters.search) params.set('search', filters.search);
	params.set('page', String(filters.page || 1));
	params.set('limit', String(filters.limit || 50));
	return params.toString();
}

export function useGetProjects(workspaceId: string, filters: ProjectFilters = {}) {
	return useQuery({
		queryKey: [queryKeys.projects, workspaceId, filters],
		queryFn: () => apiClient<ApiResponse<PaginationResponse<Project>>>(`/${workspaceId}/projects/all?${projectFilterParams(filters)}`),
		staleTime: 0,
		refetchOnMount: 'always',
	});
}

export function useGetProject(workspaceId: string, projectId?: string | null) {
	return useQuery({
		queryKey: [queryKeys.projects, workspaceId, projectId],
		enabled: !!projectId,
		queryFn: () => apiClient<ApiResponse<ProjectDetail>>(`/${workspaceId}/projects/one/${projectId}`),
	});
}

export function useCreateProjectMutation(workspaceId: string, props: { onSuccess: () => void }) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.projects],
		mutationFn: (body: ProjectWriteBody) => apiClient(`/${workspaceId}/projects/create`, { method: 'POST', data: body }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Project created successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.projects] });
				props.onSuccess();
			} else toast.error(data?.message || t('Could not create the project'));
		},
	});
}

export function useUpdateProjectMutation(workspaceId: string, props: { onSuccess: () => void }) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.projects],
		mutationFn: (body: ProjectWriteBody & { id: string }) => apiClient(`/${workspaceId}/projects/update`, { method: 'POST', data: body }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Project updated successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.projects] });
				props.onSuccess();
			} else toast.error(data?.message || t('Could not update the project'));
		},
	});
}

export function useDeleteProjectMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationKey: [queryKeys.projects],
		mutationFn: (projectId: string) => apiClient(`/${workspaceId}/projects/delete/${projectId}`, { method: 'POST' }),
		onSuccess: (data) => {
			if (data?.success) {
				toast.success(data.message || t('Project deleted successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.projects] });
			} else toast.error(data?.message || t('Could not delete the project'));
		},
	});
}
