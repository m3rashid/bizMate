'use client';

import { useGetCalendarFeedTokenQuery, useImportCalendarICSMutation } from '@/api/calendar/clients';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { Modal } from '@/components/lib/modal';
import { ModalFooter } from '@/components/lib/modalFooter';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_CREATE } from '@/utils/constants';
import { useParams } from 'next/navigation';
import { ChangeEvent, useRef } from 'react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

// The API base points at the Go backend in dev and at /api in production, so
// the same link works for both the download and the calendar subscription.
const apiBase = process.env.NEXT_PUBLIC_BACKEND_API || '';

export function CalendarInterop(props: { open: boolean; setOpen: (open: boolean) => void }) {
	const { t } = useTranslation();
	const params = useParams();
	const workspaceId = params.workspaceId as string;
	const { hasPermission } = usePermission();
	const canImport = hasPermission('calendar_event', PERMISSION_CREATE);
	const { data: feed } = useGetCalendarFeedTokenQuery(workspaceId, props.open);
	const importICS = useImportCalendarICSMutation(workspaceId);
	const fileRef = useRef<HTMLInputElement>(null);

	const feedUrl = feed?.data?.token ? `${apiBase}/calendar/feed/${feed.data.token}` : '';
	const exportUrl = `${apiBase}/${workspaceId}/calendar/ics`;

	function copyFeedUrl() {
		if (!feedUrl) return;
		navigator.clipboard.writeText(feedUrl);
		toast.success(t('Link copied'));
	}

	function handleImport(e: ChangeEvent<HTMLInputElement>) {
		const file = e.target.files?.[0];
		if (!file) return;
		file.text().then((ics) => {
			importICS.mutate(ics, {
				onSuccess: () => {
					props.setOpen(false);
					if (fileRef.current) fileRef.current.value = '';
				},
			});
		});
	}

	return (
		<Modal setOpen={() => props.setOpen(false)} open={props.open} title={t('Import, export and subscribe')}>
			<div className='flex flex-col gap-6 p-4'>
				<section className='flex flex-col gap-2'>
					<h3 className='font-semibold'>{t('Subscribe')}</h3>
					<p className='text-sm text-gray-500'>{t('In Google Calendar choose Other calendars → From URL and paste this link.')}</p>
					<div className='flex items-end gap-2'>
						<Input readOnly name='feed_url' value={feedUrl} label={t('Calendar feed')} placeholder={t('Loading...')} />
						<Button size='small' variant='simple' type='button' onClick={copyFeedUrl} disabled={!feedUrl}>
							{t('Copy')}
						</Button>
					</div>
				</section>

				<section className='flex flex-col gap-2'>
					<h3 className='font-semibold'>{t('Export')}</h3>
					<p className='text-sm text-gray-500'>{t('Download every event you can see as an .ics file.')}</p>
					<a href={exportUrl} className='text-primary hover:underline' download>
						{t('Export calendar (.ics)')}
					</a>
				</section>

				{canImport ? (
					<section className='flex flex-col gap-2'>
						<h3 className='font-semibold'>{t('Import')}</h3>
						<p className='text-sm text-gray-500'>{t('Add events from an .ics file (up to 500 events).')}</p>
						<input ref={fileRef} type='file' accept='.ics,text/calendar' aria-label={t('Choose a .ics file')} onChange={handleImport} />
					</section>
				) : null}
			</div>

			<ModalFooter>
				<Button size='small' variant='simple' type='button' onClick={() => props.setOpen(false)}>
					{t('Close')}
				</Button>
			</ModalFooter>
		</Modal>
	);
}
