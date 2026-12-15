'use client';

import FormBuilder from '@/components/apps/forms/renderer';
import { FormElementType } from '@/components/apps/forms/renderer/types';
import { Button } from '@/components/lib/button';
import { Form } from '@/utils/types';
import { FormEvent, MouseEvent, RefObject, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
	FormAnswers,
	groupIntoPages,
	isElementRequired,
	isElementVisible,
	nextPageIndex,
	previousPageIndex,
	prefillProps,
	readAnswers,
	resolvePageIndex,
} from './logic';

export type FormViewProps = {
	form?: Form;
	primaryColor?: string;
	initialAnswers?: FormAnswers;
	onAnswersChange?: (answers: FormAnswers) => void;
	editingResponse?: boolean;
} & (
	| { type: 'preview' }
	| {
			type: 'fill';
			formRef: RefObject<HTMLFormElement>;
			onSubmitClick: (e: FormEvent<HTMLFormElement>) => void;
			onCancelClick: (e: MouseEvent<HTMLButtonElement>) => void;
	  }
);

export function FormView(props: FormViewProps) {
	const { t } = useTranslation();
	const localFormRef = useRef<HTMLFormElement>(null);
	const formRef = props.type === 'fill' ? props.formRef : localFormRef;
	const formBody = useMemo(() => props.form?.form_body ?? [], [props.form]);
	const [answers, setAnswers] = useState<FormAnswers>({});
	const [currentPage, setCurrentPage] = useState(0);

	// Headless UI widgets update hidden inputs without a React event, so sync
	// answers after any interaction (including clicks in portalled listboxes).
	useEffect(() => {
		function sync() {
			requestAnimationFrame(() => {
				if (formRef.current) setAnswers(readAnswers(formRef.current, formBody));
			});
		}
		document.addEventListener('click', sync);
		document.addEventListener('keyup', sync);
		document.addEventListener('change', sync);
		document.addEventListener('input', sync);
		return () => {
			document.removeEventListener('click', sync);
			document.removeEventListener('keyup', sync);
			document.removeEventListener('change', sync);
			document.removeEventListener('input', sync);
		};
	}, [formBody, formRef]);

	useEffect(() => {
		if (props.onAnswersChange) props.onAnswersChange(answers);
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [answers]);

	if (!props.form) return null;

	const pages = groupIntoPages(formBody);
	const page = resolvePageIndex(pages, Math.min(currentPage, Math.max(pages.length - 1, 0)), answers);
	const isMultiPage = pages.length > 1;
	// a jump can end the form early: that page submits instead of advancing
	const next = nextPageIndex(pages, page, answers);
	const isLastPage = next === page || next === -1;
	// the page break that opened this step carries its title
	const pageTitle = page > 0 ? (pages[page - 1].pageBreak?.props?.title as string | undefined) : undefined;

	const pageOf = new Map<string, number>();
	pages.forEach((formPage, index) => formPage.elements.forEach((element) => pageOf.set(element.id, index)));

	function decorate(elements: FormElementType[], ownerPage?: number, parentVisible = true): FormElementType[] {
		const decorated: FormElementType[] = [];
		for (const element of elements) {
			if (element.name === 'pageBreak') continue;
			const elementPage = ownerPage ?? pageOf.get(element.id);
			const onCurrentPage = elementPage === undefined || elementPage === page;
			const visible = parentVisible && isElementVisible(element, answers);
			// a stable wrapper component keeps the real widget mounted, so its
			// uncontrolled value survives every answers update
			decorated.push({
				id: `${element.id}-section`,
				name: 'pageSection',
				props: { hidden: !(visible && onCurrentPage), inactive: !(visible && onCurrentPage) },
				children: [
					{
						...element,
						props: {
							...element.props,
							...prefillProps(element, props.initialAnswers?.[element.props?.name as string]),
							// native validation must never block on a hidden page or field
							required: element.props?.required ? isElementRequired(element, answers) && onCurrentPage : undefined,
						},
						children: element.children?.length ? decorate(element.children, elementPage, visible) : element.children,
					},
				],
			});
		}
		return decorated;
	}

	// native validation checks every mounted control, including the ones on
	// hidden pages and conditionally hidden fields: validate only the active ones
	function validateActiveControls(): boolean {
		const form = formRef.current;
		if (!form) return true;
		for (const item of Array.from(form.elements)) {
			const control = item as HTMLInputElement;
			if (typeof control.checkValidity !== 'function') continue;
			if (control.closest('[data-form-inactive="true"]')) continue;
			if (!control.checkValidity()) {
				control.reportValidity();
				return false;
			}
		}
		return true;
	}

	function handleNext(e: MouseEvent<HTMLButtonElement>) {
		e.preventDefault();
		if (props.type === 'fill' && !validateActiveControls()) return;
		const freshAnswers = formRef.current ? readAnswers(formRef.current, formBody) : answers;
		setAnswers(freshAnswers);
		const target = nextPageIndex(groupIntoPages(formBody), page, freshAnswers);
		if (target >= 0) setCurrentPage(target);
	}

	function handlePrevious(e: MouseEvent<HTMLButtonElement>) {
		e.preventDefault();
		setCurrentPage(previousPageIndex(pages, page, answers));
	}

	return (
		<form
			className='mb-8 flex w-full max-w-[650px] min-w-80 flex-col gap-4'
			ref={formRef}
			noValidate
			{...(props.type === 'fill'
				? {
						onSubmit: (e: FormEvent<HTMLFormElement>) => {
							e.preventDefault();
							if (!validateActiveControls()) return;
							props.onSubmitClick(e);
						},
					}
				: {})}
		>
			{props.type === 'fill' ? <input type='text' name='_hp' tabIndex={-1} autoComplete='off' aria-hidden='true' className='hidden' /> : null}
			{isMultiPage ? (
				<div className='flex flex-col gap-1'>
					<div className='h-2 w-full overflow-hidden rounded-full bg-gray-200'>
						<div
							className='bg-primary h-2 rounded-full transition-all'
							style={{ width: `${((page + 1) / pages.length) * 100}%`, ...(props.primaryColor ? { backgroundColor: props.primaryColor } : {}) }}
						/>
					</div>
					<p className='text-center text-xs text-gray-500'>{t('Page {{current}} of {{total}}', { current: page + 1, total: pages.length })}</p>
				</div>
			) : null}

			{isMultiPage && pageTitle ? <h2 className='text-lg font-semibold text-gray-900'>{pageTitle}</h2> : null}

			<FormBuilder formBody={decorate(formBody)} className='flex flex-col gap-4 rounded-lg border-[1px] border-gray-200 bg-white p-3 shadow-xs' />

			<div className='flex items-center justify-between gap-2 rounded-lg border-[1px] border-gray-200 bg-white p-3 shadow-xs'>
				{isMultiPage && page > 0 ? (
					<Button
						variant='simple'
						type='button'
						label={(pages[page - 1].pageBreak?.props?.previousText as string) || t('Previous')}
						onClick={handlePrevious}
					/>
				) : (
					<Button
						variant='simple'
						label={props.form.cancel_text ?? undefined}
						{...(props.type === 'fill' ? { onClick: props.onCancelClick } : { disabled: true })}
					/>
				)}

				{isMultiPage && !isLastPage ? (
					<Button
						type='button'
						variant='primary'
						label={(pages[page].pageBreak?.props?.nextText as string) || t('Next')}
						style={props.primaryColor ? { backgroundColor: props.primaryColor } : undefined}
						onClick={handleNext}
					/>
				) : (
					<Button
						type='submit'
						variant='primary'
						label={props.editingResponse ? t('Update response') : (props.form.submit_text ?? undefined)}
						style={props.primaryColor ? { backgroundColor: props.primaryColor } : undefined}
						{...(props.type === 'preview' ? { disabled: true } : {})}
					/>
				)}
			</div>
		</form>
	);
}
