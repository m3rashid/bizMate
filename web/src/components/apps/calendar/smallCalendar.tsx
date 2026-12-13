'use client';

import { daysOfWeek, months } from '@/components/lib/datePicker';
import { useCalendar } from '@/hooks/calendar';
import { activateOnKey, cn } from '@/utils/helpers';
import ChevronLeftIcon from '@heroicons/react/24/outline/ChevronLeftIcon';
import ChevronRightIcon from '@heroicons/react/24/outline/ChevronRightIcon';
import { eachDayOfInterval, endOfMonth, endOfWeek, format, isSameDay, isSameMonth, isToday, startOfMonth, startOfWeek } from 'date-fns';
import { useDateLocale } from '@/hooks/dateLocale';
import { useTranslation } from 'react-i18next';

export function SmallCalendar() {
	const { t } = useTranslation();
	const locale = useDateLocale();
	const { calendar, getActiveDate, changeCalendarDay, previousMonth, nextMonth } = useCalendar();

	function renderDates() {
		const days = eachDayOfInterval({
			start: startOfWeek(startOfMonth(getActiveDate())),
			end: endOfWeek(endOfMonth(getActiveDate())),
		});

		return (
			<div className='grid grid-cols-7 gap-1'>
				{days.map((day) => (
					<div
						key={day.toString()}
						role='button'
						tabIndex={0}
						aria-label={format(day, 'd MMMM yyyy', { locale })}
						onKeyDown={activateOnKey(() => changeCalendarDay(day.getDate()))}
						onClick={() => changeCalendarDay(day.getDate())}
						className={cn(
							'my-1 flex h-8 w-8 select-none items-center justify-center rounded-full text-center ring-2 ring-white',
							isSameDay(day, getActiveDate())
								? 'cursor-pointer bg-primary text-white hover:bg-primaryDark'
								: isSameMonth(day, getActiveDate())
									? 'cursor-pointer text-gray-800 hover:bg-primaryLight hover:ring-primaryLight'
									: 'text-gray-500',
							isToday(day) ? 'cursor-pointer ring-primary' : ''
						)}
					>
						{format(day, 'd')}
					</div>
				))}
			</div>
		);
	}

	return (
		<div className='h-fit w-full bg-white'>
			<div className='flex items-center justify-between py-2'>
				<div className='mx-2 flex items-center justify-center gap-1 font-semibold'>{`${t(months[calendar.month])} ${calendar.year}`}</div>

				<div className='flex items-center justify-between gap-4'>
					<button
						onClick={previousMonth}
						aria-label={t('Previous month')}
						className='h-6 cursor-pointer rounded-md p-1 outline-hidden focus:ring-2 focus:ring-primary'
					>
						<ChevronLeftIcon aria-hidden='true' className='h-4 w-4 text-gray-600' />
					</button>

					<button
						onClick={nextMonth}
						aria-label={t('Next month')}
						className='h-6 cursor-pointer rounded-md p-1 outline-hidden focus:ring-2 focus:ring-primary'
					>
						<ChevronRightIcon aria-hidden='true' className='h-4 w-4 text-gray-600' />
					</button>
				</div>
			</div>

			<div className='grid grid-cols-7 text-center text-gray-500'>
				{daysOfWeek.map((day) => (
					<div key={day} className='py-2'>
						{t(day)}
					</div>
				))}
			</div>
			{renderDates()}
		</div>
	);
}
