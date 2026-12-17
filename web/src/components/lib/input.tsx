'use client';

import { cn } from '@/utils/helpers';
import EyeOpen from '@heroicons/react/20/solid/EyeIcon';
import EyeClosed from '@heroicons/react/20/solid/EyeSlashIcon';
import { ChangeEvent, FC, InputHTMLAttributes, useState } from 'react';
import { useTranslation } from 'react-i18next';

export type InputProps = InputHTMLAttributes<HTMLInputElement> & {
	label?: string;
	Icon?: FC<any>;
	errorText?: string;
	labelClassName?: string;
	descriptionText?: string;
	rootClassName?: string;
	onChange?: (e: ChangeEvent<HTMLInputElement>) => void;
};

export function Input({ label, Icon, errorText, labelClassName, descriptionText, rootClassName, ...props }: InputProps) {
	const [inputType, setInputType] = useState(props.type);
	const { t } = useTranslation();

	return (
		<div className={cn('w-full', rootClassName)}>
			{label ? (
				<label htmlFor={props.name} className={cn('block text-sm font-medium leading-6 text-gray-900', labelClassName)}>
					{label}&nbsp;
					<span className='text-danger'>{props.required ? '*' : ''}</span>
				</label>
			) : null}

			{errorText ? <p className='mt-1 text-sm text-red-500'>{errorText}</p> : null}

			<div className='relative rounded-md shadow-xs'>
				{Icon ? (
					<div className='pointer-events-none absolute inset-y-0 start-0 flex items-center ps-3'>
						<Icon className='h-5 w-5 text-gray-400' aria-hidden='true' />
					</div>
				) : null}

				<input
					{...props}
					id={props.name}
					type={props.type === 'password' ? inputType : props.type}
					{...(props.type === 'password' ? { autoComplete: 'new-password' } : {})}
					className={cn(
						'block w-full rounded-md border-0 px-3 py-1.5 text-gray-900 ring-1 ring-inset ring-gray-300 placeholder:text-disabled @vsm:text-sm @vsm:leading-6',
						!Icon ? '' : 'ps-10',
						props.type === 'password' ? 'pe-10' : '',
						errorText ? 'text-red-500 ring-1 ring-inset ring-red-300 placeholder:text-red-300' : '',
						props.className
					)}
				/>

				{props.type === 'password' ? (
					<button
						type='button'
						onClick={() => setInputType((prev) => (prev === 'password' ? 'text' : 'password'))}
						aria-label={inputType === 'password' ? t('Show password') : t('Hide password')}
						className='focus-visible:outline-primary absolute inset-y-0 end-0 flex cursor-pointer items-center pe-3 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2'
					>
						{inputType === 'password' ? (
							<EyeClosed aria-hidden='true' className='h-5 w-5 text-gray-400' />
						) : (
							<EyeOpen aria-hidden='true' className='h-5 w-5 text-gray-400' />
						)}
					</button>
				) : null}
			</div>

			{descriptionText ? <p className='mt-1 text-sm text-gray-500'>{descriptionText}</p> : null}
		</div>
	);
}
