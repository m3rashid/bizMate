import { cn } from '@/utils/helpers';
import { Option } from '@/utils/types';
import { Listbox, ListboxButton, ListboxOption, ListboxOptions, Transition } from '@headlessui/react';
import CheckIcon from '@heroicons/react/24/outline/CheckIcon';
import ChevronUpDownIcon from '@heroicons/react/24/outline/ChevronUpDownIcon';
import { FC, Fragment, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

export type MultiSelectInputProps = {
	default?: string[];
	options: Array<string | Option>;
	name?: string;
	label?: string;
	allowOther?: boolean;
	value?: string[];
	className?: string;
	onChange?: (value: string[]) => void;
	optionRender?: FC<{ option: Option; selected: boolean; focus: boolean }>;
	selectedRender?: FC<{ options: Option[]; removeOption: (s: string) => void }>;

	errorText?: string;
	required?: boolean;
	labelClassName?: string;
	descriptionText?: string;
};

export function MultiSelectInput(props: MultiSelectInputProps) {
	const { t } = useTranslation();
	const [selectedOptionsValues, setSelectedOptionsValues] = useState<string[]>(props.value || props.default || []);

	const options = useMemo<Option[]>(() => {
		if (props.options.length === 0) return [];
		if (typeof props.options[0] === 'string' || typeof props.options[0] === 'number') {
			return props.options.map((op) => ({ label: op as string, value: op as string }));
		}
		return props.options as Option[];
	}, [props.options]);

	// the free-text choice is appended at render time, not saved as an option
	const allOptions = useMemo<Option[]>(
		() => (props.allowOther ? [...options, { label: t('Other'), value: '__other__' }] : options),
		// eslint-disable-next-line react-hooks/exhaustive-deps
		[options, props.allowOther]
	);

	// controlled use: an asynchronously loaded value must reach the listbox
	useEffect(() => {
		if (props.value === undefined) return;
		setSelectedOptionsValues(props.value);
	}, [props.value]);

	const selectedValuesOptions = useMemo(() => {
		const _options: Option[] = [];
		for (let i = 0; i < allOptions.length; i++) {
			if (selectedOptionsValues.includes(allOptions[i].value)) _options.push(allOptions[i]);
		}
		return _options;
	}, [selectedOptionsValues, allOptions]);

	function onListboxChange(_selectedValues: string[]) {
		const values: string[] = Array.from(new Set((_selectedValues || []).map((t: any) => (typeof t === 'string' ? t : t.value))));
		return props.onChange ? props.onChange(values) : setSelectedOptionsValues(values);
	}

	function removeSelectedValue(value: string) {
		const values = selectedOptionsValues.filter((v) => v !== value);
		return props.onChange ? props.onChange(values) : setSelectedOptionsValues(values);
	}

	return (
		<Listbox multiple value={selectedOptionsValues} onChange={onListboxChange}>
			{({ open }) => (
				<div>
					<input type='hidden' name={props.name} value={JSON.stringify(selectedOptionsValues)} />
					{props.label ? (
						<label htmlFor={props.name} className={cn('block text-sm font-medium leading-6 text-gray-900', props.labelClassName)}>
							{props.label}&nbsp;
							<span className='text-red-500'>{props.required ? '*' : ''}</span>
						</label>
					) : null}

					{props.errorText ? <p className='mt-1 text-sm text-red-500'>{props.errorText}</p> : null}

					<div className='relative w-full'>
						<ListboxButton
							id={props.name}
							aria-label={props.label || props.name}
							className='text-labelColor relative min-h-9 w-full cursor-default rounded-md bg-white py-1 pl-3 pr-10 text-left shadow-sm ring-1 ring-inset ring-gray-300 focus:outline-none focus:ring-2 focus:ring-primary sm:text-sm sm:leading-6'
						>
							<div className='flex flex-wrap gap-1'>
								{props.selectedRender ? (
									<props.selectedRender options={selectedValuesOptions} removeOption={removeSelectedValue} />
								) : (
									selectedValuesOptions.map((option) => (
										<div
											key={option.value}
											className='flex h-7 cursor-pointer select-none items-center justify-center rounded-lg border-2 border-borderColor bg-white py-1 pl-2 text-sm text-black'
										>
											{option.label}
											<span onClick={() => removeSelectedValue(option.value)} className='ml-2 rounded-r-lg bg-disabled px-2 text-xl'>
												&times;
											</span>
										</div>
									))
								)}
							</div>

							<span className='pointer-events-none absolute inset-y-0 right-0 flex items-center pr-2'>
								<ChevronUpDownIcon className='h-5 w-5 text-gray-400' aria-hidden='true' />
							</span>
						</ListboxButton>

						<Transition show={open} as={Fragment} leave='transition ease-in duration-100' leaveFrom='opacity-100' leaveTo='opacity-0'>
							<ListboxOptions
								anchor='bottom'
								className='absolute z-20 mt-1 max-h-60 w-[var(--button-width)] overflow-hidden rounded-md bg-white py-1 text-base shadow-lg ring-1 ring-black ring-opacity-5 hover:overflow-auto focus:outline-none sm:text-sm'
							>
								{allOptions.map((option) => (
									<ListboxOption
										value={option}
										key={option.value}
										className={({ focus }) =>
											cn('relative cursor-default select-none py-2 pl-3 pr-9', focus ? 'bg-primary text-white' : 'text-gray-900')
										}
									>
										{({ focus }) => {
											const selected = selectedOptionsValues.includes(option.value);

											return (
												<Fragment>
													{props.optionRender ? (
														<props.optionRender {...{ option, selected, focus }} />
													) : (
														<div className='w-full'>{option.label}</div>
													)}

													{selected ? (
														<span className={cn('absolute inset-y-0 right-0 flex items-center pr-4', focus ? 'text-white' : 'text-primary')}>
															<CheckIcon className='h-5 w-5' aria-hidden='true' />
														</span>
													) : null}
												</Fragment>
											);
										}}
									</ListboxOption>
								))}
							</ListboxOptions>
						</Transition>
					</div>

					{props.allowOther && selectedOptionsValues.includes('__other__') ? (
						<input
							type='text'
							name={`${props.name}__other`}
							required={props.required}
							placeholder={t('Other')}
							className='mt-1 block w-full rounded-md border-0 px-3 py-1.5 text-gray-900 ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 sm:text-sm sm:leading-6'
						/>
					) : null}

					{props.descriptionText ? <p className='mt-1 text-sm text-gray-500'>{props.descriptionText}</p> : null}
				</div>
			)}
		</Listbox>
	);
}
