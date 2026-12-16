'use client';

import { CalendarParamsReturnType, CalendarViewType, defaultToday } from './calendarHelpers';
import { CalendarEvent } from '@/utils/types';
import { addWeeks, addDays } from 'date-fns';
import { createContext, Dispatch, MouseEvent, PropsWithChildren, SetStateAction, useContext, useEffect, useMemo, useState } from 'react';

export type CalendarGlobalState = CalendarParamsReturnType & {
	hour: number;
	minute: number;
	endHour: number | null;
	addEditModalOpen: boolean;
	editEvent: CalendarEvent | null;
	readOnly: boolean;
};

const calendarDefaultState: CalendarGlobalState = {
	hour: 0,
	minute: 0,
	endHour: null,
	editEvent: null,
	addEditModalOpen: false,
	readOnly: false,
	...defaultToday,
};

type CalendarContextType = {
	calendar: CalendarGlobalState;
	setCalendar: Dispatch<SetStateAction<CalendarGlobalState>>;
};

const CalendarContext = createContext<CalendarContextType | null>(null);

export function CalendarProvider(props: PropsWithChildren<{ initialParams?: CalendarParamsReturnType & { readOnly?: boolean } }>) {
	const [calendar, setCalendar] = useState<CalendarGlobalState>({ ...calendarDefaultState, ...props.initialParams });

	// the server cannot know the browser's timezone: re-anchor the date after
	// hydration so a UTC server does not show yesterday to a user near midnight
	useEffect(() => {
		const today = new Date();
		setCalendar((prev) => ({ ...prev, day: today.getDate(), month: today.getMonth(), year: today.getFullYear() }));
	}, []);

	return <CalendarContext.Provider value={{ calendar, setCalendar }}>{props.children}</CalendarContext.Provider>;
}

export type UseCalendarProps = {
	initParams?: CalendarParamsReturnType;
};

export function useCalendar(/* props?: UseCalendarProps */) {
	const context = useContext(CalendarContext);
	if (!context) throw new Error('useCalendar must be used within CalendarProvider');
	const { calendar, setCalendar } = context;

	function setEditEvent(event: CalendarEvent) {
		setCalendar((prev) => ({ ...prev, editEvent: event, addEditModalOpen: true }));
	}

	function clearEditEvent() {
		setCalendar((prev) => ({ ...prev, editEvent: null, addEditModalOpen: false }));
	}

	function openAddEditModal() {
		setCalendar((prev) => ({ ...prev, addEditModalOpen: true, endHour: null }));
	}

	function closeAddEditModal() {
		setCalendar((prev) => ({ ...prev, addEditModalOpen: false }));
	}

	function resetCalendar() {
		setCalendar(calendarDefaultState);
	}

	function changeCalendarView(view: CalendarViewType) {
		setCalendar((prev) => ({ ...prev, view }));
	}

	function changeCalendarDay(day: number) {
		setCalendar((prev) => ({ ...prev, day: day }));
	}

	// keep the selected day inside the target month: day 31 in April would
	// silently normalize to May 1
	function clampDay(year: number, month: number, day: number) {
		return Math.min(day, new Date(year, month + 1, 0).getDate());
	}

	function changeCalendarMonth(month: number) {
		setCalendar((prev) => ({ ...prev, month: month, day: clampDay(prev.year, month, prev.day) }));
	}

	function previousMonth() {
		setCalendar((prev) => {
			const month = prev.month === 0 ? 11 : prev.month - 1;
			const year = prev.month === 0 ? prev.year - 1 : prev.year;
			return { ...prev, month, year, day: clampDay(year, month, prev.day) };
		});
	}

	function nextMonth() {
		setCalendar((prev) => {
			const month = prev.month === 11 ? 0 : prev.month + 1;
			const year = prev.month === 11 ? prev.year + 1 : prev.year;
			return { ...prev, month, year, day: clampDay(year, month, prev.day) };
		});
	}

	function previousWeek() {
		setCalendar((prev) => {
			const newDate = addWeeks(new Date(prev.year, prev.month, prev.day), -1);
			return { ...prev, year: newDate.getFullYear(), month: newDate.getMonth(), day: newDate.getDate() };
		});
	}

	function nextWeek() {
		setCalendar((prev) => {
			const newDate = addWeeks(new Date(prev.year, prev.month, prev.day), 1);
			return { ...prev, year: newDate.getFullYear(), month: newDate.getMonth(), day: newDate.getDate() };
		});
	}

	function previousYear() {
		setCalendar((prev) => {
			const year = prev.year - 1;
			return { ...prev, year, day: clampDay(year, prev.month, prev.day) };
		});
	}

	function nextYear() {
		setCalendar((prev) => {
			const year = prev.year + 1;
			return { ...prev, year, day: clampDay(year, prev.month, prev.day) };
		});
	}

	function shiftDay(days: number) {
		setCalendar((prev) => {
			// real date arithmetic: a hand-rolled "day 1 becomes 31" logic
			// walks forward from February 1 to March 3
			const newDate = addDays(new Date(prev.year, prev.month, prev.day), days);
			return { ...prev, year: newDate.getFullYear(), month: newDate.getMonth(), day: newDate.getDate() };
		});
	}

	function previousDay() {
		shiftDay(-1);
	}

	function nextDay() {
		shiftDay(1);
	}

	function changeCalendarYear(year: number) {
		setCalendar((prev) => ({ ...prev, year: year, day: clampDay(year, prev.month, prev.day) }));
	}

	function getActiveDate() {
		const date = new Date(calendar.year, calendar.month, calendar.day, calendar.hour, calendar.minute);
		return date;
	}

	// oxlint-disable-next-line react-hooks/exhaustive-deps
	const nexts: Record<CalendarViewType, () => void> = useMemo(() => ({ month: nextMonth, week: nextWeek, day: nextDay, agenda: nextMonth }), []);
	const prevs: Record<CalendarViewType, () => void> = useMemo(
		() => ({ month: previousMonth, week: previousWeek, day: previousDay, agenda: previousMonth }),
		// oxlint-disable-next-line react-hooks/exhaustive-deps
		[]
	);

	function handlePrevious(e: MouseEvent<HTMLButtonElement>) {
		e.preventDefault();
		(prevs as any)[calendar.view]();
	}

	function handleNext(e: MouseEvent<HTMLButtonElement>) {
		e.preventDefault();
		(nexts as any)[calendar.view]();
	}

	return {
		calendar,
		setCalendar,
		changeCalendarDay,
		changeCalendarMonth,
		changeCalendarYear,
		changeCalendarView,
		resetCalendar,
		openAddEditModal,
		closeAddEditModal,
		setEditEvent,
		clearEditEvent,
		getActiveDate,
		previousMonth,
		nextMonth,
		previousWeek,
		nextWeek,
		previousYear,
		nextYear,
		previousDay,
		nextDay,
		nexts,
		prevs,
		handlePrevious,
		handleNext,
	};
}
