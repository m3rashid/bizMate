'use client';

import { useCreateCalendarEventMutation, useDeleteCalendarEventMutation, useGetCalendarEventByIdQuery, useRespondToCalendarInviteMutation, useUpdateCalendarEventMutation } from '@/api/calendar/clients';
import { useGetWorkspaceMembersQuery, workspaceMemberOptions } from '@/api/workspaces/client';
import { AlertDialog } from '@/components/lib/alertDialog';
import { Button } from '@/components/lib/button';
import { DatePicker } from '@/components/lib/datePicker';
import { Input } from '@/components/lib/input';
import { Modal } from '@/components/lib/modal';
import { ModalFooter } from '@/components/lib/modalFooter';
import { MultiSelectInput } from '@/components/lib/multiSelectInput';
import { PageLoader } from '@/components/lib/loaders';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { TogglerInput } from '@/components/lib/toggle';
import { useCalendar } from '@/hooks/calendar';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_CREATE, PERMISSION_DELETE, PERMISSION_UPDATE } from '@/utils/constants';
import { CalendarEvent, Option } from '@/utils/types';
import { endOfDay, startOfDay } from 'date-fns';
import { useParams } from 'next/navigation';
import { FormEvent, useEffect, useState } from 'react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export type CreateEditEventProps = {};

const repeatOptions: Option[] = [
	{ label: 'Does not repeat', value: '' },
	{ label: 'Daily', value: 'FREQ=DAILY' },
	{ label: 'Weekly', value: 'FREQ=WEEKLY' },
	{ label: 'Monthly', value: 'FREQ=MONTHLY' },
];

export function AddEditEvent(props: CreateEditEventProps & { readOnly?: boolean; currentUserId: string }) {
	const { t } = useTranslation();
	const { calendar, clearEditEvent, closeAddEditModal, getActiveDate } = useCalendar();
	const params = useParams();
	const workspaceId = params.workspaceId as string;

	const createEvent = useCreateCalendarEventMutation(workspaceId);
	const updateEvent = useUpdateCalendarEventMutation(workspaceId);
	const deleteEvent = useDeleteCalendarEventMutation(workspaceId);
	const respondToInvite = useRespondToCalendarInviteMutation(workspaceId);
	const { data: members } = useGetWorkspaceMembersQuery(workspaceId);
	const { hasPermission } = usePermission();
	const canCreate = hasPermission('calendar_event', PERMISSION_CREATE);
	const canUpdate = hasPermission('calendar_event', PERMISSION_UPDATE);
	const canDelete = hasPermission('calendar_event', PERMISSION_DELETE);

	// a clicked occurrence only carries its own times: for recurring events the
	// master is fetched so the form edits the series definition, not one date
	const editingRecurring = !!calendar.editEvent?.recurrence_rule;
	const { data: masterRes } = useGetCalendarEventByIdQuery(workspaceId, editingRecurring ? calendar.editEvent!.id : null);
	const editSource: CalendarEvent | undefined = editingRecurring ? masterRes?.data : calendar.editEvent || undefined;

	const participants = editSource?.participants || [];
	const myInvite = participants.find((participant) => participant.user_id === props.currentUserId && participant.invite_status !== null);
	const invitedParticipants = participants.filter((participant) => participant.invite_status !== null && participant.invite_status !== undefined);
	// creating needs create, editing needs update; the API enforces the same
	const editable = props.readOnly ? false : calendar.editEvent ? canUpdate : canCreate;

	function inviteStatusLabel(status: number | null) {
		if (status === 1) return t('Accepted');
		if (status === -1) return t('Declined');
		return t('Pending');
	}

	function respondToInviteAndClose(accepted: boolean) {
		if (calendar.editEvent) respondToInvite.mutate({ eventId: calendar.editEvent.id, accepted });
		clearEditEvent();
	}

	const [startTime, setStartTime] = useState<Date>(getActiveDate());
	const [endTime, setEndTime] = useState<Date>(getActiveDate());
	const [repeatRule, setRepeatRule] = useState('');
	const [attendeeIds, setAttendeeIds] = useState<string[]>([]);

	// re-initialized for every modal open; the two Dates and the repeat rule
	// live here because their widgets are not native form inputs
	useEffect(() => {
		if (!calendar.addEditModalOpen) return;
		const source = editingRecurring ? masterRes?.data : calendar.editEvent;
		setAttendeeIds((source?.participants || []).map((participant) => participant.user_id));
		if (!source) return;
		setStartTime(new Date(source.start_time));
		setEndTime(new Date(source.end_time));
		setRepeatRule(source.recurrence_rule || '');
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [calendar.addEditModalOpen, masterRes]);

	function handleCreateEditEvent(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.target as HTMLFormElement).entries()) as any;
		if (!formData.name || !startTime || !endTime) {
			toast.error(t('Event name, start time and end time are required'));
			return;
		}

		const payload = {
			name: formData.name,
			description: formData.description || '',
			is_private: formData.is_private === 'on',
			start_time: (formData.is_all_day === 'on' ? startOfDay(startTime) : startTime).toISOString(),
			end_time: (formData.is_all_day === 'on' ? endOfDay(endTime) : endTime).toISOString(),
			recurrence_rule: repeatRule,
			location: formData.location || '',
			is_all_day: formData.is_all_day === 'on',
			color: formData.color || '',
			attendee_ids: attendeeIds,
		};

		if (calendar.editEvent) updateEvent.mutate({ ...payload, eventId: calendar.editEvent.id });
		else createEvent.mutate(payload);
		clearEditEvent();
	}

	function handleDelete() {
		if (calendar.editEvent) deleteEvent.mutate({ eventId: calendar.editEvent.id });
		clearEditEvent();
	}

	return (
		<Modal
			setOpen={closeAddEditModal}
			open={calendar.addEditModalOpen}
			title={calendar.editEvent ? t('Update event: {{name}}', { name: calendar.editEvent.name }) : t('New event')}
		>
			{myInvite && myInvite.invite_status === 0 ? (
				<div className='flex flex-wrap items-center gap-2 px-4 pt-4'>
					<p className='flex-1 text-sm'>{t('You are invited to this event.')}</p>
					<Button size='small' onClick={() => respondToInviteAndClose(true)}>
						{t('Accept')}
					</Button>
					<Button size='small' variant='simple' onClick={() => respondToInviteAndClose(false)}>
						{t('Decline')}
					</Button>
				</div>
			) : null}
			{editingRecurring && !editSource ? (
				<PageLoader />
			) : (
				<form key={editSource ? `${editSource.id}-${editSource.recurrence_rule || 'one-off'}` : 'new-event'} className='flex flex-col gap-4' onSubmit={handleCreateEditEvent}>
					<fieldset disabled={!editable} className='flex flex-col gap-4 p-4'>
						<Input name='name' required type='text' defaultValue={editSource?.name} label={t('Event Name')} placeholder={t('Market fit discussion')} />
						<TextAreaInput name='description' defaultValue={editSource?.description} placeholder={t('Analysis for product-market fit')} />

						<div className='flex flex-col gap-4 sm:flex-row'>
							<Input name='location' type='text' defaultValue={editSource?.location || ''} label={t('Location')} placeholder={t('Meeting room, address or link')} className='flex-grow' />
							<Input name='color' type='color' defaultValue={editSource?.color || '#2563eb'} label={t('Color')} />
						</div>

						<TogglerInput name='is_all_day' defaultChecked={editSource?.is_all_day} label={t('All day')} descriptionText={t('The event takes the whole day; the times are ignored.')} />

						<MultiSelectInput
							name='attendees'
							label={t('Attendees')}
							options={workspaceMemberOptions(members?.data || [])}
							value={attendeeIds}
							onChange={setAttendeeIds}
						/>

						{invitedParticipants.length ? (
							<ul className='flex flex-col gap-1 text-sm text-gray-500'>
								{invitedParticipants.map((participant) => (
									<li key={participant.user_id}>{`${participant.name} · ${inviteStatusLabel(participant.invite_status)}`}</li>
								))}
							</ul>
						) : null}

						<TogglerInput name='is_private' defaultChecked={editSource?.is_private} label={t('Is this event private on your calendar?')} />

						<SingleSelectInput
							name='recurrence_rule'
							label={t('Repeat')}
							options={repeatOptions.map((option) => ({ ...option, label: t(option.label as string) }))}
							value={repeatOptions.find((option) => option.value === repeatRule)?.value || ''}
							onChange={(value) => setRepeatRule(value as string)}
						/>
						{editingRecurring ? (
							<p className='text-sm text-gray-500'>{t('This event repeats — saving or deleting applies to every occurrence.')}</p>
						) : null}

						<div className='flex flex-col gap-4 sm:flex-row'>
							<DatePicker defaultValue={startTime} hour24Clock showTime required name='start_time' label={t('Start time')} className='flex-grow' onDateChange={setStartTime} />
							<DatePicker defaultValue={endTime} showTime required name='end_time' label={t('End time')} className='flex-grow' onDateChange={setEndTime} />
						</div>
					</fieldset>

					<ModalFooter className='border-t border-borderColor p-2' left={calendar.editEvent && canDelete && !props.readOnly ? (
							<AlertDialog title={t('Are you sure?')} description={t('This action cannot be undone.')} confirmAction={handleDelete}>
								<Button variant='danger' size='small' type='button'>
									{t('Delete')}
								</Button>
							</AlertDialog>
						) : undefined}>
						<Button variant='simple' size='small' type='button' onClick={clearEditEvent}>
							{t('Cancel')}
						</Button>
						{editable ? (
							<Button variant='primary' size='small' type='submit'>
								{t('Save')}
							</Button>
						) : null}
					</ModalFooter>
				</form>
			)}
		</Modal>
	);
}
