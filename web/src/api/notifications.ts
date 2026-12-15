'use client';

import { apiClient } from '@/api/config';
import { getQueryClient } from '@/api/provider';
import { queryKeys } from '@/api/queryKeys';
import { ApiResponse, PaginationResponse } from '@/utils/types';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

export type Notification = {
	id: string;
	workspace_id: string;
	user_id: string;
	category: string;
	title: string;
	body: string;
	link: string;
	entity_id?: string | null;
	subject_id?: string | null;
	in_app: boolean;
	read_at?: string | null;
	emailed_at?: string | null;
	created_at: string;
};

export type NotificationPreference = { category: string; in_app: boolean; email: boolean };

export const notificationCategories = [
	{ value: 'form_response', label: 'Form responses' },
	{ value: 'task_assigned', label: 'Task assigned' },
	{ value: 'task_comment', label: 'Task comments' },
	{ value: 'task_due', label: 'Task due dates' },
	{ value: 'calendar_event', label: 'Calendar events' },
	{ value: 'agent', label: 'Agent activity' },
];

function invalidateNotifications() {
	getQueryClient().invalidateQueries({ queryKey: [queryKeys.notifications] });
}

export function useGetNotificationsQuery(workspaceId: string, page = 1, category?: string) {
	const params = new URLSearchParams({ page: String(page), limit: '20' });
	if (category) params.set('category', category);
	return useQuery({
		queryKey: [queryKeys.notifications, workspaceId, page, category ?? ''],
		queryFn: () => apiClient<ApiResponse<PaginationResponse<Notification>>>(`/${workspaceId}/notifications/all?${params.toString()}`),
		refetchInterval: 60_000,
	});
}

export function useGetUnreadNotificationsCountQuery(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.notifications, workspaceId, 'unread'],
		queryFn: () => apiClient<ApiResponse<number>>(`/${workspaceId}/notifications/unread-count`),
		refetchInterval: 60_000,
	});
}

export function useMarkNotificationReadMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (notificationId: string) => apiClient(`/${workspaceId}/notifications/${notificationId}/read`, { method: 'POST' }),
		onSuccess: invalidateNotifications,
		onError: () => toast.error(t('Could not mark the notification as read')),
	});
}

export function useMarkAllNotificationsReadMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: () => apiClient(`/${workspaceId}/notifications/read-all`, { method: 'POST' }),
		onSuccess: () => {
			toast.success(t('Notifications marked as read'));
			invalidateNotifications();
		},
		onError: () => toast.error(t('Could not mark notifications as read')),
	});
}

export function useGetNotificationPreferencesQuery(workspaceId: string) {
	return useQuery({
		queryKey: [queryKeys.notificationPreferences, workspaceId],
		queryFn: () => apiClient<ApiResponse<NotificationPreference[]>>(`/${workspaceId}/notifications/preferences`),
	});
}

export function useUpdateNotificationPreferenceMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (preference: NotificationPreference) => apiClient(`/${workspaceId}/notifications/preferences`, { method: 'POST', data: preference }),
		onSuccess: () => {
			toast.success(t('Notification preference updated successfully'));
			getQueryClient().invalidateQueries({ queryKey: [queryKeys.notificationPreferences], exact: false });
		},
		onError: () => toast.error(t('Could not update notification preference')),
	});
}
