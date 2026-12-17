'use client';

import { Modal } from '@/components/lib/modal';
import { cn } from '@/utils/helpers';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

export function Search() {
	const { t } = useTranslation();
	const [open, setOpen] = useState(false);

	return (
		<div>
			<button
				type='button'
				onClick={() => setOpen(true)}
				className={cn(
					'w-full cursor-pointer select-none overflow-hidden rounded-full border-[1px] px-3 py-[6px] text-start text-sm text-disabledLight hover:border-primary hover:text-primary focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary @vsm:w-80 @vmd:rounded-md'
				)}
			>
				{t('Search ...')}
			</button>

			<Modal open={open} setOpen={setOpen} title={t('Search Anything')}>
				<div className='p-4 text-center'>{t('Search coming soon')}</div>
			</Modal>
		</div>
	);
}
