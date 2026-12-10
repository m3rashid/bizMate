'use client';

import { Button } from '@/components/lib/button';
import { EmptyState } from '@/components/lib/emptyState';
import { useCalendar } from '@/hooks/calendar';
import { useTranslation } from 'react-i18next';

// shown in place of a view's grid when the visible range has nothing scheduled
export function CalendarEmptyState() {
	const { t } = useTranslation();
	const { openAddEditModal } = useCalendar();

	return (
		<EmptyState
			title={t('No events found')}
			description={t('Get started by creating one')}
			action={
				<Button size='small' onClick={openAddEditModal}>
					{t('New event')}
				</Button>
			}
		/>
	);
}
