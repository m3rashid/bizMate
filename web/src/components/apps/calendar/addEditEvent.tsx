'use client';

import {
	useCreateCalendarEventMutation,
	useDeleteCalendarEventMutation,
	useFindCalendarTimeMutation,
	useGetCalendarEventByIdQuery,
	useRespondToCalendarInviteMutation,
	useUpdateCalendarEventMutation,
} from '@/api/calendar/clients';
import { useGetWorkspaceMembersQuery, workspaceMemberOptions } from '@/api/workspaces/client';
import { useGetAllRolesQuery } from '@/api/permissions/client';
import { AlertDialog } from '@/components/lib/alertDialog';
import { Button } from '@/components/lib/button';
import { DatePicker } from '@/components/lib/datePicker';
import { ColorInput } from '@/components/lib/colorInput';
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
import { endOfDay, startOfDay, addHours, setHours, addDays, addMinutes, eachDayOfInterval, format, parseISO } from 'date-fns';
import { useParams } from 'next/navigation';
import { FormEvent, useEffect, useState } from 'react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export type CreateEditEventProps = {};

const repeatOptions: Option[] = [
	{ label: 'Does not repeat', value: '' },
	{ label: 'Daily', value: 'DAILY' },
	{ label: 'Weekly', value: 'WEEKLY' },
	{ label: 'Monthly', value: 'MONTHLY' },
	{ label: 'Yearly', value: 'YEARLY' },
];

const reminderOptions: Option[] = [
	{ label: 'No reminder', value: '0' },
	{ label: '10 minutes before', value: '10' },
	{ label: '1 hour before', value: '60' },
	{ label: '1 day before', value: '1440' },
];

// stored rules are plain iCal strings; the builder edits the three parts it
// shows and keeps the rest untouched by rebuilding from them
function parseRepeatRule(rule: string) {
	const frequency = (rule.match(/FREQ=([A-Z]+)/)?.[1] || '').toUpperCase();
	const interval = rule.match(/INTERVAL=(\d+)/)?.[1] || '1';
	const untilMatch = rule.match(/UNTIL=(\d{4})(\d{2})(\d{2})/);
	return { frequency, interval, until: untilMatch ? `${untilMatch[1]}-${untilMatch[2]}-${untilMatch[3]}` : '' };
}

function buildRepeatRule(frequency: string, interval: string, until: string) {
	if (!frequency) return '';
	const parts = [`FREQ=${frequency}`];
	const every = Number(interval);
	if (every > 1) parts.push(`INTERVAL=${every}`);
	if (until) parts.push(`UNTIL=${until.replace(/-/g, '')}T235959Z`);
	return parts.join(';');
}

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
	const { data: rolesRes } = useGetAllRolesQuery(workspaceId);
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

	function inviteStatusLabel(status?: number | null) {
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
	const [repeatFrequency, setRepeatFrequency] = useState('');
	const [repeatInterval, setRepeatInterval] = useState('1');
	const [repeatUntil, setRepeatUntil] = useState('');
	const [editScope, setEditScope] = useState<'this' | 'future' | 'all'>('all');
	const [reminderMinutes, setReminderMinutes] = useState('0');
	const [attendeeIds, setAttendeeIds] = useState<string[]>([]);
	const [attendeeRoleIds, setAttendeeRoleIds] = useState<string[]>([]);
	const [findFrom, setFindFrom] = useState(format(new Date(), 'yyyy-MM-dd'));
	const [findTo, setFindTo] = useState(format(addDays(new Date(), 7), 'yyyy-MM-dd'));
	const [findDuration, setFindDuration] = useState('30');
	const [suggestedSlots, setSuggestedSlots] = useState<Date[]>([]);
	// remounts the date pickers after a suggested slot is applied
	const [slotKey, setSlotKey] = useState(0);
	const findTime = useFindCalendarTimeMutation(workspaceId);

	// re-initialized for every modal open; the two Dates and the repeat rule
	// live here because their widgets are not native form inputs
	useEffect(() => {
		if (!calendar.addEditModalOpen) return;
		const source = editingRecurring ? masterRes?.data : calendar.editEvent;
		setAttendeeIds((source?.participants || []).map((participant) => participant.user_id));
		// roles are expanded to people on save, never stored on the event
		setAttendeeRoleIds([]);
		const repeat = parseRepeatRule(source?.recurrence_rule || '');
		setRepeatFrequency(repeat.frequency);
		setRepeatInterval(repeat.interval);
		setRepeatUntil(repeat.until);
		setEditScope('all');
		setReminderMinutes(String(source?.reminder_minutes || 0));
		if (!source) {
			// a new event starts at the clicked slot, not at page load time;
			// a dragged range ends at endHour
			const start = getActiveDate();
			setStartTime(start);
			setEndTime(calendar.endHour && calendar.endHour > calendar.hour ? setHours(start, calendar.endHour) : addHours(start, 1));
			return;
		}
		setStartTime(new Date(source.start_time));
		setEndTime(new Date(source.end_time));
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [calendar.addEditModalOpen, masterRes]);

	function handleCreateEditEvent(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.target as HTMLFormElement).entries()) as any;
		if (!formData.name || !startTime || !endTime) {
			toast.error(t('Event name, start time and end time are required'));
			return;
		}

		const isAllDay = formData.is_all_day === 'on';
		// a scoped edit is about the clicked occurrence, not the series start
		const scoped = editingRecurring && editScope !== 'all' && !!calendar.editEvent;
		const baseStart = scoped ? new Date(calendar.editEvent!.start_time) : startTime;
		const baseEnd = scoped ? new Date(calendar.editEvent!.end_time) : endTime;

		const payload = {
			name: formData.name,
			description: formData.description || '',
			is_private: formData.is_private === 'on',
			start_time: (isAllDay ? startOfDay(baseStart) : baseStart).toISOString(),
			end_time: (isAllDay ? endOfDay(baseEnd) : baseEnd).toISOString(),
			recurrence_rule: buildRepeatRule(repeatFrequency, repeatInterval, repeatUntil),
			location: formData.location || '',
			is_all_day: isAllDay,
			color: formData.color || '',
			attendee_ids: attendeeIds,
			attendee_role_ids: attendeeRoleIds,
			reminder_minutes: Number(reminderMinutes) || 0,
			edit_scope: scoped ? editScope : undefined,
			occurrence_time: scoped ? new Date(calendar.editEvent!.start_time).toISOString() : undefined,
		};

		if (calendar.editEvent) updateEvent.mutate({ ...payload, eventId: calendar.editEvent.id });
		else createEvent.mutate(payload);
		clearEditEvent();
	}

	function handleDelete() {
		if (calendar.editEvent) {
			deleteEvent.mutate({
				eventId: calendar.editEvent.id,
				delete_scope: editingRecurring ? editScope : undefined,
				occurrence_time: editingRecurring ? new Date(calendar.editEvent.start_time).toISOString() : undefined,
			});
		}
		clearEditEvent();
	}

	function handleFindTime() {
		if (!findFrom || !findTo) return;
		const days = eachDayOfInterval({ start: parseISO(findFrom), end: parseISO(findTo) }).slice(0, 31);
		findTime.mutate(
			{
				attendee_ids: attendeeIds,
				duration_minutes: Number(findDuration) || 30,
				// the browser knows the timezone: search working hours per day
				windows: days.map((day) => ({
					from: setHours(startOfDay(day), 9).toISOString(),
					to: setHours(startOfDay(day), 18).toISOString(),
				})),
			},
			{ onSuccess: (res) => setSuggestedSlots((res?.data || []).map((slot) => new Date(slot))) }
		);
	}

	function applySuggestedSlot(slot: Date) {
		setStartTime(slot);
		setEndTime(addMinutes(slot, Number(findDuration) || 30));
		setSlotKey((key) => key + 1);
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
				<form
					key={editSource ? `${editSource.id}-${editSource.recurrence_rule || 'one-off'}` : 'new-event'}
					className='flex flex-col gap-4'
					onSubmit={handleCreateEditEvent}
				>
					<fieldset disabled={!editable} className='flex flex-col gap-4 p-4'>
						<Input
							name='name'
							required
							type='text'
							defaultValue={editSource?.name}
							label={t('Event Name')}
							placeholder={t('Market fit discussion')}
						/>
						<TextAreaInput
							name='description'
							label={t('Description')}
							defaultValue={editSource?.description ?? undefined}
							placeholder={t('Analysis for product-market fit')}
						/>

						<div className='flex flex-col gap-4 sm:flex-row'>
							<Input
								name='location'
								type='text'
								defaultValue={editSource?.location || ''}
								label={t('Location')}
								placeholder={t('Meeting room, address or link')}
								className='grow'
							/>
							<ColorInput name='color' defaultValue={editSource?.color || '#2563eb'} label={t('Color')} />
						</div>

						<TogglerInput
							name='is_all_day'
							defaultChecked={editSource?.is_all_day}
							label={t('All day')}
							descriptionText={t('The event takes the whole day; the times are ignored.')}
						/>

						<SingleSelectInput
							name='reminder_minutes'
							label={t('Reminder')}
							options={reminderOptions.map((option) => ({ ...option, label: t(option.label as string) }))}
							value={reminderMinutes}
							onChange={(value) => setReminderMinutes(value as string)}
						/>

						<MultiSelectInput
							name='attendees'
							label={t('Attendees')}
							options={workspaceMemberOptions(members?.data || [])}
							value={attendeeIds}
							onChange={setAttendeeIds}
						/>

						<MultiSelectInput
							name='attendee_roles'
							label={t('Attendees by role')}
							options={(rolesRes?.data.docs || []).map((role) => ({ value: role.id, label: role.display_name || role.name }))}
							value={attendeeRoleIds}
							onChange={setAttendeeRoleIds}
							descriptionText={t('Everyone in these roles is added to the event.')}
						/>

						{invitedParticipants.length ? (
							<ul className='flex flex-col gap-1 text-sm text-gray-500'>
								{invitedParticipants.map((participant) => (
									<li key={participant.user_id}>{`${participant.name} · ${inviteStatusLabel(participant.invite_status)}`}</li>
								))}
							</ul>
						) : null}

						{attendeeIds.length ? (
							<div className='border-borderColor flex flex-col gap-2 rounded-md border p-3'>
								<p className='font-medium'>{t('Find a time')}</p>
								<div className='flex flex-col gap-2 sm:flex-row'>
									<Input name='find_from' type='date' label={t('From')} value={findFrom} onChange={(e) => setFindFrom(e.target.value)} />
									<Input name='find_to' type='date' label={t('To')} value={findTo} onChange={(e) => setFindTo(e.target.value)} />
									<Input
										name='find_duration'
										type='number'
										min={15}
										step={15}
										label={t('Minutes')}
										value={findDuration}
										onChange={(e) => setFindDuration(e.target.value)}
									/>
								</div>
								<Button size='small' variant='simple' type='button' onClick={handleFindTime}>
									{t('Suggest times')}
								</Button>
								{suggestedSlots.length ? (
									<div className='flex flex-wrap gap-2'>
										{suggestedSlots.map((slot) => (
											<button
												key={slot.toISOString()}
												type='button'
												onClick={() => applySuggestedSlot(slot)}
												className='border-borderColor hover:bg-primaryLight rounded-full border px-3 py-1 text-sm'
											>
												{format(slot, 'EEE d MMM, p')}
											</button>
										))}
									</div>
								) : null}
							</div>
						) : null}

						<TogglerInput
							name='is_private'
							defaultChecked={editSource?.is_private ?? undefined}
							label={t('Is this event private on your calendar?')}
						/>

						<SingleSelectInput
							name='repeat_frequency'
							label={t('Repeat')}
							options={repeatOptions.map((option) => ({ ...option, label: t(option.label as string) }))}
							value={repeatFrequency}
							onChange={(value) => setRepeatFrequency(value as string)}
						/>
						{repeatFrequency ? (
							<div className='flex flex-col gap-4 sm:flex-row'>
								<Input
									name='repeat_interval'
									type='number'
									min={1}
									label={t('Every')}
									value={repeatInterval}
									onChange={(e) => setRepeatInterval(e.target.value)}
								/>
								<Input name='repeat_until' type='date' label={t('Until')} value={repeatUntil} onChange={(e) => setRepeatUntil(e.target.value)} />
							</div>
						) : null}
						{editingRecurring ? (
							<SingleSelectInput
								name='edit_scope'
								label={t('Apply changes to')}
								options={[
									{ label: t('This event'), value: 'this' },
									{ label: t('This and future events'), value: 'future' },
									{ label: t('All events'), value: 'all' },
								]}
								value={editScope}
								onChange={(value) => setEditScope(value as 'this' | 'future' | 'all')}
							/>
						) : null}

						<div className='flex flex-col gap-4 sm:flex-row'>
							<DatePicker
								key={`start-${slotKey}`}
								defaultValue={startTime}
								hour24Clock
								showTime
								required
								name='start_time'
								label={t('Start time')}
								className='grow'
								onDateChange={setStartTime}
							/>
							<DatePicker
								key={`end-${slotKey}`}
								defaultValue={endTime}
								hour24Clock
								showTime
								required
								name='end_time'
								label={t('End time')}
								className='grow'
								onDateChange={setEndTime}
							/>
						</div>
					</fieldset>

					<ModalFooter
						className='border-borderColor border-t p-2'
						left={
							calendar.editEvent && canDelete && !props.readOnly ? (
								<AlertDialog title={t('Are you sure?')} description={t('This action cannot be undone.')} confirmAction={handleDelete}>
									<Button variant='danger' size='small' type='button'>
										{t('Delete')}
									</Button>
								</AlertDialog>
							) : undefined
						}
					>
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
