'use client';

import { cn } from '@/utils/helpers';
import { ChangeEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

export type FileUploadInputProps = {
	name: string;
	label?: string;
	required?: boolean;
	accept?: string;
	maxSizeMb?: number;
	descriptionText?: string;
};

export function FileUploadInput({ name, label, required, accept, maxSizeMb, descriptionText }: FileUploadInputProps) {
	const { t } = useTranslation();
	const [sizeError, setSizeError] = useState('');

	function onChange(e: ChangeEvent<HTMLInputElement>) {
		const file = e.target.files?.[0];
		setSizeError(file && maxSizeMb && file.size > maxSizeMb * 1024 * 1024 ? t('File is larger than {{max}} MB', { max: maxSizeMb }) : '');
	}

	return (
		<div className='w-full'>
			{label ? (
				<label htmlFor={name} className='block text-sm font-medium leading-6 text-gray-900'>
					{label}&nbsp;<span className='text-red-500'>{required ? '*' : ''}</span>
				</label>
			) : null}
			<input
				id={name}
				name={name}
				type='file'
				accept={accept}
				required={required}
				onChange={onChange}
				className={cn(
					'block w-full cursor-pointer rounded-md border-0 text-sm text-gray-900 ring-1 ring-inset ring-gray-300 file:mr-3 file:cursor-pointer file:border-0 file:bg-gray-100 file:px-3 file:py-1.5 file:text-sm file:font-medium hover:file:bg-gray-200',
					sizeError ? 'ring-red-300' : ''
				)}
			/>
			{sizeError ? <p className='mt-1 text-sm text-red-500'>{sizeError}</p> : null}
			{descriptionText ? <p className='mt-1 text-sm text-gray-500'>{descriptionText}</p> : null}
		</div>
	);
}
