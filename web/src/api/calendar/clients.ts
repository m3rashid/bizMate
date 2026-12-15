'use client';

import { apiClient } from '@/api/config';
import { getQueryClient } from '@/api/provider';
import { queryKeys } from '@/api/queryKeys';
import { CalendarFeedToken } from '@/api/generated/contracts';
import { useCalendar } from '@/hooks/calendar';
import { CalendarParams, getCalendarUrlQuery } from '@/hooks/calendarHelpers';
import { ApiResponse, CalendarEvent } from '@/utils/types';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useParams } from 'next/navigation';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export function useGetCalendarEventsQuery(workspaceId: string) {
	const { calendar } = useCalendar();
	const params = useParams();
	// the [userId] route segment names whose calendar is open; the API answers
	// public workspace events for anyone else and adds their private ones only
	// when it is your own id
	const requestedUserId = typeof params?.userId === 'string' ? params.userId : '';
	// agenda lists the same range as the month grid; there is no /agenda route
	const apiView = calendar.view === 'agenda' ? 'month' : calendar.view;
	const urlQuery =
		getCalendarUrlQuery({
			view: apiView,
			year: calendar.year,
			month: calendar.month,
			day: calendar.day,
		} as CalendarParams) + (requestedUserId ? `&user_id=${requestedUserId}` : '');

	return useQuery({
		queryKey: [queryKeys.calendarEvents, workspaceId, calendar.view, urlQuery],
		queryFn: () => apiClient<ApiResponse<CalendarEvent[]>>(`/${workspaceId}/calendar/${apiView}?${urlQuery}`),
		staleTime: 0,
		refetchOnMount: 'always',
	});
}

export type CalendarEventPayload = {
	name: string;
	description?: string;
	is_private: boolean;
	start_time: string;
	end_time: string;
	recurrence_rule?: string;
	location?: string;
	is_all_day?: boolean;
	color?: string;
	attendee_ids?: string[];
	attendee_role_ids?: string[];
	reminder_minutes?: number;
	edit_scope?: string;
	occurrence_time?: string;
};

export function useGetCalendarEventByIdQuery(workspaceId: string, eventId: string | null) {
	return useQuery({
		queryKey: [queryKeys.calendarEvents, workspaceId, 'single', eventId],
		queryFn: () => apiClient<ApiResponse<CalendarEvent>>(`/${workspaceId}/calendar/single/${eventId}`),
		enabled: !!eventId,
		staleTime: 0,
	});
}

export function useCreateCalendarEventMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (data: CalendarEventPayload) => apiClient(`/${workspaceId}/calendar/create`, { method: 'POST', data }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Event created successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.calendarEvents] });
			} else toast.error(data.message || t('Could not create event'));
		},
	});
}

export function useUpdateCalendarEventMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (data: CalendarEventPayload & { eventId: string }) =>
			apiClient(`/${workspaceId}/calendar/update`, {
				method: 'POST',
				data: {
					event_id: data.eventId,
					name: data.name,
					description: data.description,
					is_private: data.is_private,
					start_time: data.start_time,
					end_time: data.end_time,
					recurrence_rule: data.recurrence_rule,
					location: data.location,
					is_all_day: data.is_all_day,
					color: data.color,
					attendee_ids: data.attendee_ids,
					attendee_role_ids: data.attendee_role_ids,
					reminder_minutes: data.reminder_minutes,
					edit_scope: data.edit_scope,
					occurrence_time: data.occurrence_time,
				},
			}),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Event updated successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.calendarEvents] });
			} else toast.error(data.message || t('Could not update event'));
		},
	});
}

export type FindTimePayload = {
	attendee_ids: string[];
	duration_minutes: number;
	windows: Array<{ from: string; to: string }>;
};

export function useFindCalendarTimeMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (data: FindTimePayload) => apiClient<ApiResponse<string[]>>(`/${workspaceId}/calendar/find-time`, { method: 'POST', data }),
		onError: () => toast.error(t('Could not find a time')),
	});
}

export function useGetCalendarFeedTokenQuery(workspaceId: string, enabled: boolean) {
	return useQuery({
		queryKey: [queryKeys.calendarEvents, workspaceId, 'feed'],
		queryFn: () => apiClient<ApiResponse<CalendarFeedToken>>(`/${workspaceId}/calendar/feed`),
		enabled,
		staleTime: Infinity,
	});
}

export function useImportCalendarICSMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (ics: string) => apiClient(`/${workspaceId}/calendar/import`, { method: 'POST', data: { ics } }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Calendar events imported successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.calendarEvents] });
			} else toast.error(data.message || t('Could not import events'));
		},
	});
}

export function useRespondToCalendarInviteMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (data: { eventId: string; accepted: boolean }) =>
			apiClient(`/${workspaceId}/calendar/invite/respond`, { method: 'POST', data: { event_id: data.eventId, accepted: data.accepted } }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Invite response saved'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.calendarEvents] });
			} else toast.error(data.message || t('Could not save invite response'));
		},
	});
}

export function useDeleteCalendarEventMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (data: { eventId: string; delete_scope?: string; occurrence_time?: string }) =>
			apiClient(`/${workspaceId}/calendar/delete/${data.eventId}`, {
				method: 'POST',
				data: { delete_scope: data.delete_scope, occurrence_time: data.occurrence_time },
			}),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Event deleted successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.calendarEvents] });
			} else toast.error(data.message || t('Could not delete event'));
		},
	});
}
