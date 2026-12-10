'use client';

import { normalizeHex } from '@/utils/color';
import { cn } from '@/utils/helpers';
import { Popover, PopoverButton, PopoverPanel } from '@headlessui/react';
import { useState } from 'react';
import { HexColorInput, HexColorPicker } from 'react-colorful';
import { useTranslation } from 'react-i18next';

export const defaultColorPresets = ['#f48a8a', '#2563eb', '#16a34a', '#d97706', '#7c3aed', '#dc2626'];

export type ColorInputProps = {
	name: string;
	label?: string;
	defaultValue?: string;
	required?: boolean;
	errorText?: string;
	descriptionText?: string;
	presets?: string[];
	rootClassName?: string;
};

export function ColorInput({
	name,
	label,
	defaultValue,
	required,
	errorText,
	descriptionText,
	presets = defaultColorPresets,
	rootClassName,
}: ColorInputProps) {
	const { t } = useTranslation();
	const [color, setColor] = useState(() => normalizeHex(defaultValue ?? '#000000'));

	return (
		<div className={cn('w-full', rootClassName)}>
			{label ? (
				<label htmlFor={name} className='block text-sm font-medium leading-6 text-gray-900'>
					{label}&nbsp;
					<span className='text-danger'>{required ? '*' : ''}</span>
				</label>
			) : null}

			{errorText ? <p className='mt-1 text-sm text-red-500'>{errorText}</p> : null}

			<input type='hidden' name={name} value={color} />

			<Popover className='relative'>
				<PopoverButton
					id={name}
					className={cn(
						'flex w-full cursor-pointer items-center gap-2 rounded-md border-0 px-3 py-1.5 ring-1 ring-inset ring-gray-300 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
						errorText ? 'ring-red-300' : ''
					)}
				>
					<span className='h-5 w-5 shrink-0 rounded border border-black/10' style={{ backgroundColor: color }} />
					<span className='font-mono text-sm uppercase text-gray-900'>{color}</span>
				</PopoverButton>

				<PopoverPanel
					transition
					className='absolute left-0 z-10 mt-1.5 w-max rounded-lg bg-white p-4 shadow-lg ring-1 ring-primary ring-opacity-25 transition data-[closed]:-translate-y-4 data-[closed]:opacity-0 data-[enter]:duration-200 data-[leave]:duration-150 data-[enter]:ease-out data-[leave]:ease-in'
				>
					<HexColorPicker color={color} onChange={setColor} />
					<HexColorInput
						color={color}
						onChange={(value) => setColor(normalizeHex(value, color))}
						prefixed
						aria-label={t('Color')}
						className='mt-3 w-full rounded-md border-0 px-3 py-1.5 font-mono text-sm uppercase text-gray-900 ring-1 ring-inset ring-gray-300'
					/>
					<div className='mt-3 flex flex-wrap gap-2'>
						{presets.map((preset) => (
							<button
								key={preset}
								type='button'
								title={preset}
								aria-label={preset}
								onClick={() => setColor(normalizeHex(preset))}
								className={cn(
									'h-6 w-6 cursor-pointer rounded-full border border-black/10 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
									color === normalizeHex(preset) ? 'ring-2 ring-primary ring-offset-1' : ''
								)}
								style={{ backgroundColor: preset }}
							/>
						))}
					</div>
				</PopoverPanel>
			</Popover>

			{descriptionText ? <p className='mt-1 text-sm text-gray-500'>{descriptionText}</p> : null}
		</div>
	);
}
