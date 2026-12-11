'use client';

import { CalendarParamsReturnType, CalendarViewType, defaultToday } from './calendarHelpers';
import { CalendarEvent } from '@/utils/types';
import { addWeeks } from 'date-fns';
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

	function changeCalendarMonth(month: number) {
		setCalendar((prev) => ({ ...prev, month: month }));
	}

	function previousMonth() {
		setCalendar((prev) => ({
			...prev,
			month: prev.month === 0 ? 11 : prev.month - 1,
			year: prev.month === 0 ? prev.year - 1 : prev.year,
		}));
	}

	function nextMonth() {
		setCalendar((prev) => ({
			...prev,
			month: prev.month === 11 ? 0 : prev.month + 1,
			year: prev.month === 11 ? prev.year + 1 : prev.year,
		}));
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
		setCalendar((prev) => ({ ...prev, year: prev.year - 1 }));
	}

	function nextYear() {
		setCalendar((prev) => ({ ...prev, year: prev.year + 1 }));
	}

	function previousDay() {
		setCalendar((prev) => ({
			...prev,
			day: prev.day === 1 ? 31 : prev.day - 1,
			month: prev.day === 1 ? prev.month - 1 : prev.month,
			year: prev.day === 1 ? prev.year : prev.year,
		}));
	}

	function nextDay() {
		setCalendar((prev) => ({
			...prev,
			day: prev.day === 31 ? 1 : prev.day + 1,
			month: prev.day === 31 ? prev.month + 1 : prev.month,
			year: prev.day === 31 ? prev.year : prev.year,
		}));
	}

	function changeCalendarYear(year: number) {
		setCalendar((prev) => ({ ...prev, year: year }));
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
