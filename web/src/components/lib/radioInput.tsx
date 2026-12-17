'use client';

import { cn } from '@/utils/helpers';
import { shuffleArray } from '@/utils/helpers';
import { Option } from '@/utils/types';
import { Radio, RadioGroup } from '@headlessui/react';
import CheckCircleIcon from '@heroicons/react/24/solid/CheckCircleIcon';
import { InputHTMLAttributes, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

export type SimpleRadioProps = InputHTMLAttributes<HTMLInputElement> & {
	options: Array<string | Option>;
	label?: string;
	shuffle?: boolean;
	allowOther?: boolean;
	errorText?: string;
	labelClassName?: string;
	descriptionText?: string;
	radioGroupClassName?: string;
	onChange?: (val: string) => void;
	radioClassname?: (props: { focus: boolean }) => string;
};

export function RadioInput(props: SimpleRadioProps) {
	const { t } = useTranslation();
	const [selected, setSelected] = useState<string | undefined>((props.value ?? props.defaultValue) as string | undefined);
	useEffect(() => {
		if (props.value !== undefined) setSelected(props.value as string);
	}, [props.value]);
	const options = useMemo(() => {
		if (props.options.length === 0) return [{ label: t('No options available'), value: '' }];
		if (props.shuffle) shuffleArray(props.options);
		if (typeof props.options[0] === 'string' || typeof props.options[0] === 'number') {
			return props.options.map<Option>((op) => ({ label: op as string, value: op as string }));
		}
		return props.options as Option[];
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [props.options]);

	return (
		<fieldset className='w-full'>
			{props.label ? (
				<label htmlFor={props.name} className={cn('block text-sm font-medium leading-6 text-gray-900', props.labelClassName)}>
					{props.label}&nbsp;
					<span className='text-red-500'>{props.required ? '*' : ''}</span>
				</label>
			) : null}
			{props.descriptionText ? <p className='mt-1 text-sm text-gray-500'>{props.descriptionText}</p> : null}
			{props.errorText ? <p className='mt-1 text-sm text-red-500'>{props.errorText}</p> : null}

			<RadioGroup
				name={props.name}
				value={selected}
				onChange={(value: string) => {
					setSelected(value);
					if (props.onChange) props.onChange(value);
				}}
				className={cn(
					'block w-full rounded-md py-1.5 text-gray-900 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-indigo-600 @vsm:text-sm @vsm:leading-6',
					props.radioGroupClassName
				)}
			>
				{options.map((option) => (
					<Radio
						key={option.value}
						value={option.value}
						defaultChecked={option.value === props.defaultValue}
						className={({ focus }) => cn('relative flex cursor-pointer p-[2px]', props.radioClassname ? props.radioClassname({ focus }) : '')}
					>
						{({ checked }) => (
							<div className='flex w-full gap-2'>
								{checked ? (
									<CheckCircleIcon className='text-primary h-5 w-5' />
								) : (
									<div className='border-primaryLight h-5 w-5 rounded-full border-2' />
								)}
								{option.label}
							</div>
						)}
					</Radio>
				))}

				{props.allowOther ? (
					<>
						<Radio value='__other__' className='relative flex cursor-pointer p-[2px]'>
							{({ checked }) => (
								<div className='flex w-full gap-2'>
									{checked ? (
										<CheckCircleIcon className='text-primary h-5 w-5' />
									) : (
										<div className='border-primaryLight h-5 w-5 rounded-full border-2' />
									)}
									{t('Other')}
								</div>
							)}
						</Radio>
						{selected === '__other__' ? (
							<input
								type='text'
								name={`${props.name}__other`}
								required={props.required}
								placeholder={t('Other')}
								className='@vsm:text-sm @vsm:leading-6 mt-1 block w-full rounded-md border-0 px-3 py-1.5 text-gray-900 ring-1 ring-gray-300 ring-inset placeholder:text-gray-400'
							/>
						) : null}
					</>
				) : null}
			</RadioGroup>
		</fieldset>
	);
}
