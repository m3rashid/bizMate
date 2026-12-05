'use client';

import { apiClient } from '@/api/config';
import { getQueryClient } from '@/api/provider';
import { queryKeys } from '@/api/queryKeys';
import { useCalendar } from '@/hooks/calendar';
import { CalendarParams, getCalendarUrlQuery } from '@/hooks/calendarHelpers';
import { ApiResponse, CalendarEvent } from '@/utils/types';
import { useMutation, useQuery } from '@tanstack/react-query';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export function useGetCalendarEventsQuery(workspaceId: string) {
	const { calendar } = useCalendar();
	const urlQuery = getCalendarUrlQuery({
		view: calendar.view,
		year: calendar.year,
		month: calendar.month,
		week: calendar.week,
		day: calendar.day,
	} as CalendarParams);

	return useQuery({
		queryKey: [queryKeys.calendarEvents, workspaceId, calendar.view, urlQuery],
		queryFn: () => apiClient<ApiResponse<CalendarEvent[]>>(`/${workspaceId}/calendar/${calendar.view}?${urlQuery}`),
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
				data: { event_id: data.eventId, name: data.name, description: data.description, is_private: data.is_private, start_time: data.start_time, end_time: data.end_time },
			}),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Event updated successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.calendarEvents] });
			} else toast.error(data.message || t('Could not update event'));
		},
	});
}

export function useDeleteCalendarEventMutation(workspaceId: string) {
	const { t } = useTranslation();
	return useMutation({
		mutationFn: (data: { eventId: string }) => apiClient(`/${workspaceId}/calendar/delete/${data.eventId}`, { method: 'POST' }),
		onSuccess: (data) => {
			if (data && data.success) {
				toast.success(data.message || t('Event deleted successfully'));
				getQueryClient().invalidateQueries({ queryKey: [queryKeys.calendarEvents] });
			} else toast.error(data.message || t('Could not delete event'));
		},
	});
}
