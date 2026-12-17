'use client';

import { SingleSelectInput } from './singleSelectInput';
import { activateOnKey, cn } from '@/utils/helpers';
import { Listbox, ListboxButton, ListboxOptions, Transition } from '@headlessui/react';
import { CalendarDaysIcon, ChevronLeftIcon, ChevronRightIcon } from '@heroicons/react/24/outline';
import { addMonths, format, startOfMonth, endOfMonth, eachDayOfInterval, startOfWeek, endOfWeek, isSameMonth, isToday, isSameDay } from 'date-fns';
import React, { Fragment, useEffect, useReducer } from 'react';
import { useTranslation } from 'react-i18next';
import { useDateLocale } from '@/hooks/dateLocale';

export const daysOfWeek = ['Su', 'Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa'];
export const months = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
const minutes = Array.from({ length: 60 }, (_, i) => i.toFixed().padStart(2, '0'));
const hours24 = Array.from({ length: 24 }, (_, i) => i.toFixed().padStart(2, '0'));
const hours12 = Array.from({ length: 12 }, (_, i) => i.toFixed().padStart(2, '0'));

const am_pm = ['AM', 'PM'] as const;
type AmPm = (typeof am_pm)[number];

export function getYearRange() {
	const currentYear = new Date().getFullYear();
	const endYear = currentYear + 40;
	const startYear = currentYear - 60;
	const years: string[] = [];
	for (let i = startYear; i <= endYear; i++) years.push(i.toString());
	return years;
}

type State = {
	currentMonth: Date;
	// null until the user picks a day: a required date field must stay empty
	selectedDate: Date | null;
	currentYearValue: string;
	currentMonthValue: string;
	selectedHour: string;
	selectedMinute: string;
	selectedAmPm: AmPm;
};

type Action =
	| { type: 'NEXT_MONTH' }
	| { type: 'PREVIOUS_MONTH' }
	| { type: 'CHANGE_MONTH'; month: string }
	| { type: 'CHANGE_YEAR'; year: string }
	| { type: 'SELECT_DATE'; date: Date }
	| { type: 'SELECT_HOUR'; hour: string; hour24?: boolean }
	| { type: 'SELECT_MINUTE'; minute: string }
	| { type: 'SELECT_AM_PM'; value: AmPm };

function datePickerReducer(state: State, action: Action): State {
	if (action.type === 'NEXT_MONTH') {
		const nextMonth = addMonths(state.currentMonth, 1);
		return {
			...state,
			currentMonth: nextMonth,
			currentMonthValue: months[nextMonth.getMonth()],
			currentYearValue: nextMonth.getFullYear().toString(),
		};
	} else if (action.type === 'PREVIOUS_MONTH') {
		const previousMonth = addMonths(state.currentMonth, -1);
		return {
			...state,
			currentMonth: previousMonth,
			currentMonthValue: months[previousMonth.getMonth()],
			currentYearValue: previousMonth.getFullYear().toString(),
		};
	} else if (action.type === 'CHANGE_MONTH') {
		const newMonth = months.indexOf(action.month);
		// never mutate the Date in state, and pin the day to 1: Jan 31 to February would otherwise roll into March
		const newDate = new Date(state.currentMonth.getFullYear(), newMonth, 1);
		return {
			...state,
			currentMonth: newDate,
			currentMonthValue: months[newDate.getMonth()],
		};
	} else if (action.type === 'CHANGE_YEAR') {
		const newYear = parseInt(action.year);
		const newDate = new Date(newYear, state.currentMonth.getMonth(), 1);
		return {
			...state,
			currentMonth: newDate,
			currentYearValue: newYear.toString(),
			currentMonthValue: months[newDate.getMonth()],
		};
	} else if (action.type === 'SELECT_DATE') {
		const newDate = new Date(action.date);
		if (state.selectedDate) {
			newDate.setHours(state.selectedDate.getHours(), state.selectedDate.getMinutes());
		}
		return { ...state, selectedDate: newDate };
	} else if (action.type === 'SELECT_HOUR') {
		if (!state.selectedDate) return { ...state, selectedHour: action.hour };
		const newDate = new Date(state.selectedDate);
		const parsed = parseInt(action.hour, 10);
		if (!isNaN(parsed)) {
			// in 12-hour mode the picked hour is 1-12 and the meridiem decides it
			newDate.setHours(action.hour24 ? parsed : (parsed % 12) + (state.selectedAmPm === 'PM' ? 12 : 0));
		}
		return { ...state, selectedDate: newDate, selectedHour: action.hour };
	} else if (action.type === 'SELECT_MINUTE') {
		if (!state.selectedDate) return { ...state, selectedMinute: action.minute };
		const newDate = new Date(state.selectedDate);
		if (!isNaN(parseInt(action.minute, 10))) newDate.setMinutes(parseInt(action.minute, 10));
		return { ...state, selectedDate: newDate, selectedMinute: action.minute };
	} else if (action.type === 'SELECT_AM_PM') {
		if (!state.selectedDate) return { ...state, selectedAmPm: action.value };
		const newDate = new Date(state.selectedDate);
		const hour12 = parseInt(state.selectedHour, 10) % 12;
		newDate.setHours(hour12 + (action.value === 'PM' ? 12 : 0));
		return { ...state, selectedDate: newDate, selectedAmPm: action.value };
	}
	return state;
}

export type DatePickerProps = {
	name: string;
	className?: string;
	label?: string;
	showTime?: boolean;
	hour24Clock?: boolean;

	value?: string;

	errorText?: string;
	required?: boolean;
	labelClassName?: string;
	descriptionText?: string;
	defaultValue?: Date;
	onDateChange?: (date: Date) => void;
};

export const DatePicker = (props: DatePickerProps) => {
	const { t } = useTranslation();
	const locale = useDateLocale();
	const { onDateChange } = props;

	// only an explicit default/value preselects a day; otherwise empty until picked (a required date must not pass unseen)
	const initialDate = props.defaultValue ?? (props.value ? new Date(props.value) : null);
	const initialHour = initialDate?.getHours() ?? 0;

	const [state, dispatch] = useReducer(datePickerReducer, {
		currentMonth: initialDate ?? new Date(),
		selectedDate: initialDate,
		currentMonthValue: months[(initialDate ?? new Date()).getMonth()],
		currentYearValue: (initialDate ?? new Date()).getFullYear().toString(),
		selectedHour: (props.hour24Clock ? initialHour : initialHour % 12 || 12).toFixed().padStart(2, '0'),
		selectedMinute: (initialDate?.getMinutes() ?? 0).toFixed().padStart(2, '0'),
		selectedAmPm: initialHour >= 12 ? 'PM' : 'AM',
	});

	// the Listbox is not a native form input: surface the chosen date+time to the parent
	useEffect(() => {
		if (state.selectedDate) onDateChange?.(state.selectedDate);
	}, [state.selectedDate, onDateChange]);

	function renderDates() {
		const endDate = endOfWeek(endOfMonth(state.currentMonth));
		const startDate = startOfWeek(startOfMonth(state.currentMonth));
		const days = eachDayOfInterval({ start: startDate, end: endDate });

		return (
			<div className='grid grid-cols-7 gap-1'>
				{days.map((day) => (
					<div
						key={day.toString()}
						role='button'
						tabIndex={0}
						onKeyDown={activateOnKey(() => dispatch({ type: 'SELECT_DATE', date: day }))}
						onClick={() => dispatch({ type: 'SELECT_DATE', date: day })}
						className={cn(
							'select-none rounded-full p-2 text-center',
							isToday(day) ? 'cursor-pointer ring-2 ring-primary' : '',
							state.selectedDate && isSameDay(day, state.selectedDate)
								? 'cursor-pointer bg-primary text-white hover:bg-primaryDark'
								: isSameMonth(day, state.currentMonth)
									? 'cursor-pointer hover:bg-primaryLight'
									: 'text-gray-400'
						)}
					>
						{format(day, 'd')}
					</div>
				))}
			</div>
		);
	}

	return (
		<div className='flex items-end gap-1'>
			<input type='hidden' name={props.name} value={state.selectedDate ? state.selectedDate.toISOString() : ''} />
			<Listbox value={state.selectedDate}>
				{({ open }) => (
					<div className={props.className}>
						{props.label ? (
							<label htmlFor={props.name} className={cn('block text-sm font-medium leading-6 text-gray-900', props.labelClassName)}>
								{props.label}&nbsp;
								<span className='text-red-500'>{props.required ? '*' : ''}</span>
							</label>
						) : null}

						{props.errorText ? <p className='mt-1 text-sm text-red-500'>{props.errorText}</p> : null}

						<div className='relative w-full'>
							<ListboxButton className='relative w-full rounded-md shadow-xs'>
								<div className='placeholder:text-disabled @vsm:text-sm @vsm:leading-6 block w-full rounded-md border-0 px-3 py-1.5 pe-10 text-gray-900 ring-1 ring-gray-300 ring-inset'>
									{state.selectedDate ? (
										format(state.selectedDate, 'EEEE, dd MMM yyyy', { locale })
									) : (
										<span className='text-disabled'>{t('Pick a date')}</span>
									)}
								</div>

								<div className='pointer-events-none absolute inset-y-0 end-0 flex items-center pe-3'>
									<CalendarDaysIcon className='h-5 w-5 text-gray-400' aria-hidden='true' />
								</div>
							</ListboxButton>

							<Transition show={open} as={Fragment} leave='transition ease-in duration-100' leaveFrom='opacity-100' leaveTo='opacity-0'>
								<ListboxOptions className='@vsm:text-sm absolute z-10 mt-1 w-fit min-w-[300px] overflow-auto rounded-md bg-white text-base shadow-lg ring-1 ring-black/5 focus:outline-hidden'>
									<div className={cn('h-fit w-full bg-white p-2 @vsm:p-3', props.className)}>
										<div className='mb-3 flex items-center justify-between py-2'>
											<button
												onClick={(e) => {
													e.preventDefault();
													dispatch({ type: 'PREVIOUS_MONTH' });
												}}
												className='focus:ring-primary h-6 cursor-pointer rounded-md p-1 ring-1 ring-gray-300 outline-hidden ring-inset focus:ring-2'
											>
												<ChevronLeftIcon className='h-4 w-4 text-gray-400' />
											</button>

											<div className='mx-2 flex items-center justify-center gap-1'>
												<SingleSelectInput
													options={months.map((month) => ({ label: t(month), value: month }))}
													value={state.currentMonthValue}
													buttonClassName='min-h-6 py-0.5'
													onChange={(newMonth) => dispatch({ type: 'CHANGE_MONTH', month: newMonth })}
												/>

												<SingleSelectInput
													options={getYearRange()}
													value={state.currentYearValue}
													buttonClassName='min-h-6 py-0.5'
													onChange={(nextYear) => dispatch({ type: 'CHANGE_YEAR', year: nextYear })}
												/>
											</div>

											<button
												onClick={(e) => {
													e.preventDefault();
													dispatch({ type: 'NEXT_MONTH' });
												}}
												className='focus:ring-primary h-6 cursor-pointer rounded-md p-1 ring-1 ring-gray-300 outline-hidden ring-inset focus:ring-2'
											>
												<ChevronRightIcon className='h-4 w-4 text-gray-400' />
											</button>
										</div>

										<div className='grid grid-cols-7 text-center text-gray-400'>
											{daysOfWeek.map((day) => (
												<div key={day} className='py-2'>
													{t(day)}
												</div>
											))}
										</div>
										{renderDates()}
									</div>
								</ListboxOptions>
							</Transition>
						</div>
					</div>
				)}
			</Listbox>

			{props.showTime ? (
				<Listbox>
					{({ open }) => (
						<div className='relative min-w-28'>
							<ListboxButton className='relative rounded-md shadow-xs'>
								<div className='placeholder:text-disabled @vsm:text-sm @vsm:leading-6 block rounded-md border-0 px-3 py-1.5 text-gray-900 ring-1 ring-gray-300 ring-inset'>
									{`${state.selectedHour}:${state.selectedMinute}${props.hour24Clock ? '' : ' ' + t(state.selectedAmPm)}`}
								</div>
							</ListboxButton>

							<Transition show={open} as={Fragment} leave='transition ease-in duration-100' leaveFrom='opacity-100' leaveTo='opacity-0'>
								<div
									className={cn(
										'absolute z-10 mt-1 flex w-fit select-none rounded-md bg-white px-3 py-2 text-base shadow-lg ring-1 ring-black/5 focus:outline-hidden @vsm:text-sm',
										props.hour24Clock ? 'w-32' : 'w-48'
									)}
								>
									<div className='flex max-h-64 grow flex-col gap-1 overflow-hidden px-1 py-0 hover:overflow-auto'>
										{(props.hour24Clock ? hours24 : hours12).map((hour) => (
											<div
												key={`hour-${hour}`}
												role='button'
												tabIndex={0}
												onKeyDown={activateOnKey(() => dispatch({ type: 'SELECT_HOUR', hour, hour24: props.hour24Clock }))}
												onClick={() => dispatch({ type: 'SELECT_HOUR', hour, hour24: props.hour24Clock })}
												className='cursor-pointer rounded-md px-1 py-0.5 text-center hover:bg-gray-200'
											>
												{hour}
											</div>
										))}
									</div>

									<div className='flex max-h-64 grow flex-col gap-1 overflow-hidden px-1 py-0 hover:overflow-auto'>
										{minutes.map((minute) => (
											<div
												key={`minute-${minute}`}
												role='button'
												tabIndex={0}
												onKeyDown={activateOnKey(() => dispatch({ type: 'SELECT_MINUTE', minute }))}
												onClick={() => dispatch({ type: 'SELECT_MINUTE', minute })}
												className='cursor-pointer rounded-md px-1 py-0.5 text-center hover:bg-gray-200'
											>
												{minute}
											</div>
										))}
									</div>

									{!props.hour24Clock ? (
										<div className='flex max-h-64 grow flex-col gap-1 px-1 py-0'>
											{am_pm.map((value) => (
												<div
													key={`ampm-${value}`}
													role='button'
													tabIndex={0}
													onKeyDown={activateOnKey(() => dispatch({ type: 'SELECT_AM_PM', value }))}
													onClick={() => dispatch({ type: 'SELECT_AM_PM', value })}
													className='cursor-pointer rounded-md p-1 text-center hover:bg-gray-200'
												>
													{value}
												</div>
											))}
										</div>
									) : null}
								</div>
							</Transition>
						</div>
					)}
				</Listbox>
			) : null}
		</div>
	);
};
