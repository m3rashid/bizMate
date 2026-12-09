'use client';

import { Button } from '@/components/lib/button';
import { Modal } from '@/components/lib/modal';
import { Form } from '@/utils/types';
import { QRCodeSVG } from 'qrcode.react';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

export type ShareFormModalProps = {
	form?: Form;
	workspaceId: string;
	open: boolean;
	setOpen: (open: boolean) => void;
};

export function ShareFormModal({ form, workspaceId, open, setOpen }: ShareFormModalProps) {
	const { t } = useTranslation();
	const [url, setUrl] = useState('');

	useEffect(() => {
		if (!form || typeof window === 'undefined') return;
		setUrl(`${window.location.origin}/app/${workspaceId}/forms/${form.id}`);
	}, [form, workspaceId]);

	const embedCode = `<iframe src="${url}" width="100%" height="600" style="border:0" title="${form?.title ?? ''}"></iframe>`;

	function copy(value: string, message: string) {
		void navigator.clipboard.writeText(value);
		toast.success(message);
	}

	return (
		<Modal open={open} setOpen={setOpen} title={t('Share form')}>
			<div className='flex flex-col gap-5 p-4'>
				<div className='flex flex-col gap-1'>
					<label className='text-sm font-medium text-gray-900'>{t('Form link')}</label>
					<div className='flex items-center gap-2'>
						<code className='min-w-0 flex-1 truncate rounded bg-gray-100 p-2 text-xs'>{url}</code>
						<Button size='small' onClick={() => copy(url, t('Copied Form URL to clipboard'))}>
							{t('Copy')}
						</Button>
					</div>
				</div>

				<div className='flex flex-col gap-1'>
					<label className='text-sm font-medium text-gray-900'>{t('QR code')}</label>
					<div className='w-fit rounded-md border border-borderColor bg-white p-2'>
						<QRCodeSVG value={url || ' '} size={160} />
					</div>
				</div>

				<div className='flex flex-col gap-1'>
					<label className='text-sm font-medium text-gray-900'>{t('Embed this form')}</label>
					<textarea
						readOnly
						rows={3}
						value={embedCode}
						className='w-full rounded-md border-0 px-3 py-1.5 font-mono text-xs text-gray-900 ring-1 ring-inset ring-gray-300'
					/>
					<Button size='small' variant='simple' className='self-start' onClick={() => copy(embedCode, t('Embed code copied'))}>
						{t('Copy embed code')}
					</Button>
				</div>
			</div>
		</Modal>
	);
}
