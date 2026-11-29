'use client';

import { useCreateCalendarEventMutation, useDeleteCalendarEventMutation, useUpdateCalendarEventMutation } from '@/api/calendar/clients';
import { Button } from '@/components/lib/button';
import { DatePicker } from '@/components/lib/datePicker';
import { Input } from '@/components/lib/input';
import { Modal } from '@/components/lib/modal';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { TogglerInput } from '@/components/lib/toggle';
import { useCalendar } from '@/hooks/calendar';
import { useParams } from 'next/navigation';
import { FormEvent, useEffect, useState } from 'react';
import { toast } from 'sonner';

export type CreateEditEventProps = {};

export function AddEditEvent(props: CreateEditEventProps) {
	const { calendar, clearEditEvent, closeAddEditModal, getActiveDate } = useCalendar();
	const params = useParams();
	const workspaceId = params.workspaceId as string;

	const createEvent = useCreateCalendarEventMutation(workspaceId);
	const updateEvent = useUpdateCalendarEventMutation(workspaceId);
	const deleteEvent = useDeleteCalendarEventMutation(workspaceId);

	const [startTime, setStartTime] = useState<Date>(getActiveDate());
	const [endTime, setEndTime] = useState<Date>(getActiveDate());

	// the DatePickers live in a keyed subtree, so their state resets per open;
	// the two Dates are tracked here and re-initialized for every modal open
	useEffect(() => {
		if (!calendar.addEditModalOpen) return;
		setStartTime(calendar.editEvent ? new Date(calendar.editEvent.start_time) : getActiveDate());
		setEndTime(calendar.editEvent ? new Date(calendar.editEvent.end_time) : getActiveDate());
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [calendar.addEditModalOpen, calendar.editEvent]);

	function handleCreateEditEvent(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.target as HTMLFormElement).entries()) as any;
		if (!formData.name || !startTime || !endTime) {
			toast.error('Event name, start time and end time are required');
			return;
		}

		const payload = {
			name: formData.name,
			description: formData.description || '',
			is_private: formData.is_private === 'on',
			start_time: startTime.toISOString(),
			end_time: endTime.toISOString(),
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
			title={calendar.editEvent ? `Update event: ${calendar.editEvent.name}` : 'Create a new event'}
		>
			<form key={calendar.editEvent ? calendar.editEvent.id : 'new-event'} className='flex flex-col gap-4' onSubmit={handleCreateEditEvent}>
				<div className='flex flex-col gap-4 p-4'>
					<Input name='name' required type='text' defaultValue={calendar.editEvent?.name} label='Event Name' placeholder='Market fit discussion' />
					<TextAreaInput name='description' defaultValue={calendar.editEvent?.description} placeholder='Analysis for product-market fit' />
					<TogglerInput name='is_private' defaultChecked={calendar.editEvent?.is_private} label='Is this event private on your calendar?' />

					<div className='flex flex-col gap-4 sm:flex-row'>
						<DatePicker defaultValue={calendar.editEvent ? new Date(calendar.editEvent.start_time) : getActiveDate()} hour24Clock showTime required name='start_time' label='Start time' className='flex-grow' onDateChange={setStartTime} />
						<DatePicker defaultValue={calendar.editEvent ? new Date(calendar.editEvent.end_time) : getActiveDate()} showTime required name='end_time' label='End time' className='flex-grow' onDateChange={setEndTime} />
					</div>
				</div>

				<div className='flex items-center justify-between border-t border-borderColor p-2'>
					{calendar.editEvent ? (
						<Button variant='danger' size='small' type='button' onClick={handleDelete}>
							Delete
						</Button>
					) : (
						<span />
					)}
					<div className='flex items-center gap-2'>
						<Button variant='simple' size='small' type='button' onClick={clearEditEvent}>
							Cancel
						</Button>
						<Button variant='primary' size='small' type='submit'>
							Save
						</Button>
					</div>
				</div>
			</form>
		</Modal>
	);
}
