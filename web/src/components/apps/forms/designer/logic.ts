import { FormElementType } from '@/components/apps/forms/renderer/types';

export type FormAnswers = Record<string, unknown>;

export type FormPage = {
	elements: FormElementType[];
	pageBreak?: FormElementType;
};

export function flattenFormBody(formBody: FormElementType[]): FormElementType[] {
	const flat: FormElementType[] = [];
	for (const element of formBody) {
		flat.push(element);
		if (element.children?.length) flat.push(...flattenFormBody(element.children));
	}
	return flat;
}

// answerMatches compares one answer with the value a condition expects.
// Lists match when they contain the value; an empty expectation only asks
// that the field was answered.
export function answerMatches(answer: unknown, expected: string): boolean {
	if (answer === undefined || answer === null || answer === '') return false;
	if (Array.isArray(answer)) {
		if (expected === '') return answer.length > 0;
		return answer.map(String).includes(expected);
	}
	return expected === '' || String(answer) === expected;
}

export function isElementVisible(element: FormElementType, answers: FormAnswers): boolean {
	const field = element.props?.showIfField as string | undefined;
	if (!field) return true;
	const expected = (element.props?.showIfValue as string | undefined) ?? '';
	return answerMatches(answers[field], expected);
}

export function isElementRequired(element: FormElementType, answers: FormAnswers): boolean {
	if (!isElementVisible(element, answers)) return false;
	if (element.props?.required) return true;
	const field = element.props?.requiredIfField as string | undefined;
	if (!field) return false;
	const expected = (element.props?.requiredIfValue as string | undefined) ?? '';
	return answerMatches(answers[field], expected);
}

export function groupIntoPages(formBody: FormElementType[], answers: FormAnswers): FormPage[] {
	const pages: FormPage[] = [{ elements: [] }];
	for (const element of formBody) {
		if (element.name === 'pageBreak') {
			pages[pages.length - 1].pageBreak = element;
			pages.push({ elements: [] });
			continue;
		}
		if (!isElementVisible(element, answers)) continue;
		pages[pages.length - 1].elements.push(element);
	}
	return pages;
}

export function nextPageIndex(pages: FormPage[], current: number, answers: FormAnswers): number {
	const pageBreak = pages[current]?.pageBreak;
	let target = current + 1;
	if (pageBreak?.props?.jumpIfField) {
		const expected = (pageBreak.props?.jumpIfValue as string | undefined) ?? '';
		if (answerMatches(answers[pageBreak.props.jumpIfField as string], expected)) {
			const jump = Number(pageBreak.props?.jumpToPage);
			if (Number.isInteger(jump) && jump > current + 1) target = jump - 1;
		}
	}

	// clamp to a real page (a trailing page break leaves an empty last page)
	const clamped = Math.min(Math.max(target, current + 1), pages.length - 1);
	for (let index = clamped; index < pages.length; index++) {
		if (pages[index].elements.length > 0) return index;
	}
	for (let index = clamped - 1; index > current; index--) {
		if (pages[index].elements.length > 0) return index;
	}
	return current;
}

export function previousPageIndex(pages: FormPage[], current: number): number {
	for (let index = current - 1; index >= 0; index--) {
		if (pages[index].elements.length > 0) return index;
	}
	return 0;
}

export function prefillProps(element: FormElementType, initial: unknown): Record<string, unknown> {
	if (initial === undefined || initial === null || initial === '') return {};
	if (element.name === 'dateInput') return { defaultValue: new Date(initial as string) };
	if (element.name === 'singleSelectInput' || element.name === 'multiSelectInput') return { default: initial };
	if (element.name === 'togglerInput') return { defaultChecked: !!initial };
	return { defaultValue: initial };
}

// readAnswers normalizes the form's raw FormData into comparable answers.
export function readAnswers(form: HTMLFormElement, formBody: FormElementType[]): FormAnswers {
	const answers = Object.fromEntries(new FormData(form).entries()) as FormAnswers;
	for (const element of flattenFormBody(formBody)) {
		const name = element.props?.name as string | undefined;
		if (!name) continue;
		if (element.name === 'togglerInput') answers[name] = answers[name] === 'on';
		if (element.name === 'multiSelectInput' && typeof answers[name] === 'string') {
			try {
				answers[name] = JSON.parse(answers[name] as string);
			} catch {
				answers[name] = [];
			}
		}
	}
	return answers;
}
