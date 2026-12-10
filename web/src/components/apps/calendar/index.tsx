'use client';

import { AddEditEvent } from './addEditEvent';
import { CalendarHeader } from './calendarHeader';
import { FullSizeCalendar } from './fullCalendar';
import { LeftCalendarSidebar } from './leftCalendarSidebar';
import { Button } from '@/components/lib/button';
import { CalendarProvider } from '@/hooks/calendar';
import { CalendarParamsReturnType } from '@/hooks/calendarHelpers';
import { InformationCircleIcon } from '@heroicons/react/24/outline';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

export type FullSizeCalendarProps = CalendarParamsReturnType & {};

const betaNoticeKey = 'calendarBetaDismissed';

export function Calendar(params: CalendarParamsReturnType) {
	const { t } = useTranslation();
	// read after mount so the server render and the first client render agree
	const [showBetaNotice, setShowBetaNotice] = useState(false);

	useEffect(() => {
		setShowBetaNotice(window.localStorage.getItem(betaNoticeKey) !== 'true');
	}, []);

	function dismissBetaNotice() {
		window.localStorage.setItem(betaNoticeKey, 'true');
		setShowBetaNotice(false);
	}

	return (
		<CalendarProvider>
			<AddEditEvent />
			<CalendarHeader />

			{showBetaNotice ? (
				<div className='mb-4 flex flex-wrap items-center gap-3 rounded-md border border-primaryLight bg-primaryLight px-3 py-2 text-sm'>
					<InformationCircleIcon aria-hidden='true' className='h-5 w-5 shrink-0 text-primary' />
					<p className='flex-1'>{t('Calendar is still in Beta, some features might not work now. Please be cautious !!')}</p>
					<Button size='small' variant='simple' onClick={dismissBetaNotice}>
						{t('Got it')}
					</Button>
				</div>
			) : null}

			<div className='flex h-full flex-col gap-4 sm:flex-row'>
				<LeftCalendarSidebar />
				<FullSizeCalendar />
			</div>
		</CalendarProvider>
	);
}
