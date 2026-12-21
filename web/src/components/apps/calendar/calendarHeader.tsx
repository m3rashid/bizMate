import { useNavigate, useParams } from '@tanstack/react-router';

import { useGetWorkspaceMembersQuery } from '@/api/workspaces/client';
import { Button } from '@/components/lib/button';
import { months } from '@/components/lib/datePicker';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { useCalendar } from '@/hooks/calendar';
import { calendarViewTypes } from '@/hooks/calendarHelpers';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_CREATE } from '@/utils/constants';
import { toSentenceCase } from '@/utils/helpers';
import ChevronLeftIcon from '@heroicons/react/24/outline/ChevronLeftIcon';
import ChevronRightIcon from '@heroicons/react/24/outline/ChevronRightIcon';
import { isToday } from 'date-fns';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { CalendarInterop } from './calendarInterop';

export function CalendarHeader(props: { readOnly?: boolean }) {
	const { t } = useTranslation();
	const { openAddEditModal, calendar, changeCalendarView, handleNext, handlePrevious, resetCalendar, getActiveDate } = useCalendar();
	const params = useParams({ strict: false });
	const navigate = useNavigate();
	const workspaceId = params.workspaceId as string;
	const viewedUserId = typeof params.userId === 'string' ? params.userId : '';
	const { data: members } = useGetWorkspaceMembersQuery(workspaceId);
	const { hasPermission } = usePermission();
	const canCreate = hasPermission('calendar_event', PERMISSION_CREATE);
	const [interopOpen, setInteropOpen] = useState(false);

	return (
		<div className='@vsm:flex-row @vsm:p-3 flex flex-col items-center justify-between gap-4 p-2'>
			<div className='flex flex-wrap items-center gap-4'>
				<h1 className='me-4 text-xl font-semibold'>{t('Calendar Events')}</h1>

				{!isToday(getActiveDate()) ? (
					<Button variant='simple' size='small' onClick={resetCalendar}>
						{t('Today')}
					</Button>
				) : null}

				<h3 className='text-xl'>{`${t(months[calendar.month])} ${calendar.year}`}</h3>
			</div>

			<div className='flex items-center gap-4'>
				<div className='ring-disabledLight flex items-center justify-between gap-4 rounded-md px-2 py-1 ring-1'>
					<button onClick={handlePrevious} aria-label={t('Previous')} className='h-6 cursor-pointer rounded-md p-1 outline-hidden'>
						<ChevronLeftIcon aria-hidden='true' className='h-4 w-4 text-gray-600' />
					</button>

					<button onClick={handleNext} aria-label={t('Next')} className='h-6 cursor-pointer rounded-md p-1 outline-hidden'>
						<ChevronRightIcon aria-hidden='true' className='h-4 w-4 text-gray-600' />
					</button>
				</div>

				<SingleSelectInput
					label={t('Calendar')}
					value={viewedUserId}
					buttonClassName='min-h-7 max-h-[34px]'
					onChange={(value) => navigate({ href: `/app/${workspaceId}/calendar/${value}` })}
					options={(members?.data || []).map((member) => ({ label: member.name, value: member.id }))}
				/>

				<SingleSelectInput
					label={t('View')}
					value={calendar.view}
					buttonClassName='min-h-7 max-h-[34px]'
					onChange={(value) => changeCalendarView(value as any)}
					options={calendarViewTypes.map((val) => ({ label: t(toSentenceCase(val)), value: val }))}
				/>

				<Button size='small' variant='simple' onClick={() => setInteropOpen(true)}>
					{t('Import / export')}
				</Button>

				{props.readOnly || !canCreate ? null : (
					<Button size='small' onClick={openAddEditModal}>
						{t('New event')}
					</Button>
				)}
			</div>

			<CalendarInterop open={interopOpen} setOpen={setInteropOpen} />
		</div>
	);
}
