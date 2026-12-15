import type * as Domain from '@/api/generated/domain';
import { FormElementType } from '@/components/apps/forms/renderer/types';
import { WorkflowConditionSet } from '@/utils/types';

export type FormAnswers = Record<string, unknown>;

export type LogicOperator =
	| 'equals'
	| 'not_equals'
	| 'contains'
	| 'not_contains'
	| 'starts_with'
	| 'ends_with'
	| 'gt'
	| 'gte'
	| 'lt'
	| 'lte'
	| 'in'
	| 'exists'
	| 'not_exists'
	| 'is_empty';

export type LogicCondition = { field: string; operator: LogicOperator; value?: unknown };
export type LogicGroup = { match: 'all' | 'any'; conditions: LogicCondition[] };
export type LogicConditionSet = { match: 'all' | 'any'; groups: LogicGroup[] };
// The generated domain types carry the stored JSON shape; the designer refines
// the condition match/operator fields into its own literal unions.
export type FormJump = Omit<Domain.FormJump, 'condition' | 'target'> & { condition: LogicConditionSet; target: number | 'end' };
export type FormLogic = Omit<Domain.FormLogic, 'show' | 'require' | 'jumps'> & {
	show?: LogicConditionSet;
	require?: LogicConditionSet;
	jumps?: FormJump[];
};

export const logicOperators: LogicOperator[] = [
	'equals',
	'not_equals',
	'contains',
	'not_contains',
	'starts_with',
	'ends_with',
	'gt',
	'gte',
	'lt',
	'lte',
	'in',
	'exists',
	'not_exists',
	'is_empty',
];

export const operatorsWithoutValue: LogicOperator[] = ['exists', 'not_exists', 'is_empty'];

// Notification rules travel as contract condition sets (match/operator are
// plain strings there); the editor works with the literal designer unions.
export const toLogicConditionSet = (set: WorkflowConditionSet): LogicConditionSet => ({
	match: set.match,
	groups: set.groups.map((group) => ({
		match: group.match,
		conditions: group.conditions.map((condition) => ({
			field: condition.field,
			operator: logicOperators.includes(condition.operator as LogicOperator) ? (condition.operator as LogicOperator) : 'equals',
			value: condition.value,
		})),
	})),
});

export const toWorkflowConditionSet = (set: LogicConditionSet): WorkflowConditionSet => ({
	match: set.match,
	groups: set.groups.map((group) => ({
		match: group.match,
		conditions: group.conditions.map((condition) => ({ field: condition.field, operator: condition.operator, value: condition.value })),
	})),
});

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

// lookupPath mirrors the server: a dotted path walks nested objects, and the
// "trigger." prefix is ignored.
function lookupPath(payload: FormAnswers, path: string): { value: unknown; exists: boolean } {
	const clean = path.trim().replace(/^trigger\./, '');
	if (clean === '') return { value: payload, exists: true };
	let current: unknown = payload;
	for (const part of clean.split('.')) {
		if (typeof current !== 'object' || current === null) return { value: undefined, exists: false };
		if (!(part in (current as Record<string, unknown>))) return { value: undefined, exists: false };
		current = (current as Record<string, unknown>)[part];
	}
	return { value: current, exists: true };
}

function toNumber(value: unknown): number | null {
	if (typeof value === 'number') return Number.isNaN(value) ? null : value;
	if (typeof value === 'string' && value.trim() !== '') {
		const parsed = Number(value);
		return Number.isNaN(parsed) ? null : parsed;
	}
	return null;
}

function toStringValue(value: unknown): string {
	if (value === null || value === undefined) return '';
	if (typeof value === 'string') return value;
	if (typeof value === 'number' || typeof value === 'boolean') return String(value);
	return JSON.stringify(value) ?? String(value);
}

function isEmptyValue(value: unknown): boolean {
	if (value === null || value === undefined) return true;
	if (typeof value === 'string') return value === '';
	if (Array.isArray(value)) return value.length === 0;
	if (typeof value === 'object') return Object.keys(value as object).length === 0;
	return false;
}

function valuesEqual(left: unknown, right: unknown): boolean {
	const leftNumber = toNumber(left);
	const rightNumber = toNumber(right);
	if (leftNumber !== null && rightNumber !== null) return leftNumber === rightNumber;
	return toStringValue(left) === toStringValue(right);
}

function valueInList(actual: unknown, list: unknown): boolean {
	if (Array.isArray(list)) return list.some((item) => valuesEqual(actual, item));
	return valuesEqual(actual, list);
}

export function evaluateCondition(condition: LogicCondition, answers: FormAnswers): boolean {
	const { value: actual, exists } = lookupPath(answers, condition.field);
	const operator = condition.operator || 'equals';
	switch (operator) {
		case 'exists':
			return exists && actual !== null && actual !== undefined;
		case 'not_exists':
			return !exists || actual === null || actual === undefined;
		case 'is_empty':
			return !exists || isEmptyValue(actual);
	}
	if (!exists) return false;
	switch (operator) {
		case 'equals':
			return valuesEqual(actual, condition.value);
		case 'not_equals':
			return !valuesEqual(actual, condition.value);
		case 'contains':
			return toStringValue(actual).includes(toStringValue(condition.value));
		case 'not_contains':
			return !toStringValue(actual).includes(toStringValue(condition.value));
		case 'starts_with':
			return toStringValue(actual).startsWith(toStringValue(condition.value));
		case 'ends_with':
			return toStringValue(actual).endsWith(toStringValue(condition.value));
		case 'in':
			return valueInList(actual, condition.value);
		case 'gt': {
			const left = toNumber(actual);
			const right = toNumber(condition.value);
			return left !== null && right !== null && left > right;
		}
		case 'gte': {
			const left = toNumber(actual);
			const right = toNumber(condition.value);
			return left !== null && right !== null && left >= right;
		}
		case 'lt': {
			const left = toNumber(actual);
			const right = toNumber(condition.value);
			return left !== null && right !== null && left < right;
		}
		case 'lte': {
			const left = toNumber(actual);
			const right = toNumber(condition.value);
			return left !== null && right !== null && left <= right;
		}
	}
	return false;
}

// evaluateConditionSet mirrors the server exactly: the root match joins
// groups, each group's match joins its conditions, and no groups means true.
export function evaluateConditionSet(set: LogicConditionSet | undefined, answers: FormAnswers): boolean {
	if (!set || !set.groups?.length) return true;
	const any = (set.match || '').toLowerCase() === 'any';
	for (const group of set.groups) {
		if (!group.conditions?.length) continue;
		const groupAny = (group.match || '').toLowerCase() === 'any';
		let groupMatched = !groupAny;
		for (const condition of group.conditions) {
			const matched = evaluateCondition(condition, answers);
			groupMatched = groupAny ? groupMatched || matched : groupMatched && matched;
		}
		if (any && groupMatched) return true;
		if (!any && !groupMatched) return false;
	}
	return !any;
}

export function elementLogic(element: FormElementType | undefined): FormLogic {
	if (!element) return {};
	return (element.props?.logic as FormLogic | undefined) ?? {};
}

export function isElementVisible(element: FormElementType, answers: FormAnswers): boolean {
	const logic = elementLogic(element);
	if (!logic.show) return true;
	return evaluateConditionSet(logic.show, answers);
}

export function isElementRequired(element: FormElementType, answers: FormAnswers): boolean {
	if (!isElementVisible(element, answers)) return false;
	if (element.props?.required) return true;
	const logic = elementLogic(element);
	if (!logic.require) return false;
	return evaluateConditionSet(logic.require, answers);
}

function visibleElementCount(elements: FormElementType[], answers: FormAnswers): number {
	let count = 0;
	for (const element of elements) {
		if (isElementVisible(element, answers)) count++;
		count += visibleElementCount(element.children ?? [], answers);
	}
	return count;
}

// groupIntoPages keeps every element: page numbers are jump targets, so
// hidden pages must not renumber the form. Rendering filters visibility.
export function groupIntoPages(formBody: FormElementType[]): FormPage[] {
	const pages: FormPage[] = [{ elements: [] }];
	for (const element of formBody) {
		if (element.name === 'pageBreak') {
			pages[pages.length - 1].pageBreak = element;
			pages.push({ elements: [] });
			continue;
		}
		pages[pages.length - 1].elements.push(element);
	}
	return pages;
}

export function pageIsDisplayable(page: FormPage, answers: FormAnswers): boolean {
	const show = elementLogic(page.pageBreak).show;
	if (show && !evaluateConditionSet(show, answers)) return false;
	return visibleElementCount(page.elements, answers) > 0;
}

export function resolvePageIndex(pages: FormPage[], current: number, answers: FormAnswers): number {
	for (let index = Math.max(current, 0); index < pages.length; index++) {
		if (pageIsDisplayable(pages[index], answers)) return index;
	}
	for (let index = Math.min(current, pages.length) - 1; index >= 0; index--) {
		if (pageIsDisplayable(pages[index], answers)) return index;
	}
	return 0;
}

// nextPageIndex mirrors the server: the first matching jump wins, may move
// forward or backward, and returns -1 when the form ends.
export function nextPageIndex(pages: FormPage[], current: number, answers: FormAnswers): number {
	let target = current + 1;
	let jumped = false;
	for (const jump of elementLogic(pages[current]?.pageBreak).jumps ?? []) {
		if (!evaluateConditionSet(jump.condition, answers)) continue;
		if (jump.target === 'end') return -1;
		target = Number(jump.target) - 1;
		jumped = true;
		break;
	}
	if (jumped && target === current) target = current + 1;
	if (target < 0) target = 0;
	if (target > pages.length - 1) target = pages.length - 1;
	for (let index = target; index < pages.length; index++) {
		if (pageIsDisplayable(pages[index], answers)) return index;
	}
	for (let index = target - 1; index >= 0; index--) {
		if (pageIsDisplayable(pages[index], answers)) return index;
	}
	return current;
}

export function previousPageIndex(pages: FormPage[], current: number, answers: FormAnswers): number {
	for (let index = current - 1; index >= 0; index--) {
		if (pageIsDisplayable(pages[index], answers)) return index;
	}
	return 0;
}

export function prefillProps(element: FormElementType, initial: unknown): Record<string, unknown> {
	if (initial === undefined || initial === null || initial === '') return {};
	if (element.name === 'dateInput') return { defaultValue: new Date(initial as string) };
	if (element.name === 'singleSelectInput' || element.name === 'multiSelectInput') return { default: initial };
	if (element.name === 'togglerInput') return { defaultChecked: !!initial };
	if (element.name === 'ratingInput') return { defaultValue: Number(initial) };
	return { defaultValue: initial };
}

// elements that carry no answer and therefore need no name
const layoutElements = new Set(['text', 'sectionHeading', 'divider', 'pageBreak', 'image', 'link', 'code', 'paragraph']);

// native checkboxes submit 'on' and the stored body may already hold booleans:
// normalize before sending so a re-save never flips required back to false
export function toFormBodyPayload(formBody: FormElementType[]): FormElementType[] {
	return formBody.map((element) => {
		const required = (element.props as Record<string, unknown>)?.required;
		if (!required) return element;
		return { ...element, props: { ...element.props, required: required === true || required === 'on' } };
	});
}

function conditionSets(logic: FormLogic): LogicConditionSet[] {
	const sets: LogicConditionSet[] = [];
	if (logic.show) sets.push(logic.show);
	if (logic.require) sets.push(logic.require);
	for (const jump of logic.jumps ?? []) sets.push(jump.condition);
	return sets;
}

// validateFormBody catches the mistakes that would otherwise only surface as
// a backend error after a save round-trip.
export function validateFormBody(formBody: FormElementType[], t: (key: string, options?: Record<string, unknown>) => string): string | null {
	const elements = flattenFormBody(formBody);
	const counts = new Map<string, number>();
	for (const element of elements) {
		const name = element.props?.name as string | undefined;
		if (name) counts.set(name, (counts.get(name) ?? 0) + 1);
	}

	for (const [name, count] of counts) {
		if (count > 1) return t('Field names must be unique: {{name}}', { name });
	}

	const pageCount = formBody.filter((element) => element.name === 'pageBreak').length + 1;
	for (const element of elements) {
		if (layoutElements.has(element.name) && element.name !== 'pageBreak') continue;
		const name = element.props?.name as string | undefined;
		if (!layoutElements.has(element.name) && !name) return t('Every input needs a name');

		if (['singleSelectInput', 'radioInput', 'multiSelectInput'].includes(element.name)) {
			const options = element.props?.options;
			if (!Array.isArray(options) || options.length === 0) {
				return t('{{label}} needs at least one option', { label: (element.props?.label as string) || name });
			}
		}

		const logic = elementLogic(element);
		for (const set of conditionSets(logic)) {
			for (const group of set.groups ?? []) {
				for (const condition of group.conditions ?? []) {
					if (!condition.field || !counts.has(condition.field)) return t('A condition references a field that no longer exists');
					if (!logicOperators.includes(condition.operator)) return t('A condition uses an unknown operator');
				}
			}
		}
		for (const jump of logic.jumps ?? []) {
			if (jump.target === 'end') continue;
			const target = Number(jump.target);
			if (!Number.isInteger(target) || target < 1 || target > pageCount) return t('A page jump must point at an existing page');
		}
	}

	return null;
}

export type LogicIssue = { severity: 'warning' | 'error'; message: string; elementId?: string };

// lintLogic flags logic that is technically valid but will not behave as the
// designer expects: cycles, conditions that can never match, and dead jumps.
export function lintLogic(formBody: FormElementType[]): LogicIssue[] {
	const issues: LogicIssue[] = [];
	const elements = flattenFormBody(formBody);
	const names = new Set(elements.map((element) => element.props?.name as string).filter(Boolean));
	const pageCount = formBody.filter((element) => element.name === 'pageBreak').length + 1;

	// field -> fields its visibility/requirement depends on
	const dependencies = new Map<string, Set<string>>();
	const addDependency = (from: string, to: string) => {
		if (!from) return;
		if (!dependencies.has(from)) dependencies.set(from, new Set());
		dependencies.get(from)!.add(to);
	};

	for (const element of elements) {
		const name = element.props?.name as string | undefined;
		const logic = elementLogic(element);
		for (const set of conditionSets(logic)) {
			const conditions = (set.groups ?? []).flatMap((group) => group.conditions ?? []);
			if (conditions.length === 0) {
				issues.push({ severity: 'warning', message: 'This condition is always true', elementId: element.id });
			}
			const seen = new Map<string, Set<string>>();
			for (const condition of conditions) {
				if (!names.has(condition.field)) {
					issues.push({ severity: 'error', message: `A condition references the missing field "${condition.field}"`, elementId: element.id });
					continue;
				}
				if (name) addDependency(name, condition.field);
				if (!seen.has(condition.field)) seen.set(condition.field, new Set());
				seen.get(condition.field)!.add(condition.operator);
			}
			for (const [field, operators] of seen) {
				if (operators.has('equals') && operators.has('not_equals')) {
					issues.push({ severity: 'warning', message: `The field "${field}" can never match both equals and not equals`, elementId: element.id });
				}
			}
		}
		for (const jump of logic.jumps ?? []) {
			if (jump.target === 'end') continue;
			const target = Number(jump.target);
			if (!Number.isInteger(target) || target < 1 || target > pageCount) {
				issues.push({ severity: 'error', message: 'A page jump points outside the form', elementId: element.id });
			}
		}
	}

	// circular references: field A depends on B, and B (transitively) on A
	const visiting = new Set<string>();
	const visited = new Set<string>();
	const reported = new Set<string>();
	function walk(field: string, path: string[]) {
		if (visiting.has(field)) {
			const cycle = path.slice(path.indexOf(field));
			const key = [...cycle].sort().join('|');
			if (!reported.has(key)) {
				reported.add(key);
				issues.push({ severity: 'warning', message: `Circular condition: ${[...cycle, field].join(' depends on ')}` });
			}
			return;
		}
		if (visited.has(field)) return;
		visiting.add(field);
		for (const dependency of dependencies.get(field) ?? []) walk(dependency, [...path, field]);
		visiting.delete(field);
		visited.add(field);
	}
	for (const field of dependencies.keys()) walk(field, []);

	// a field shown only when a later field is answered can never appear on first pass
	elements.forEach((element, index) => {
		const logic = elementLogic(element);
		if (!logic.show) return;
		for (const group of logic.show.groups ?? []) {
			for (const condition of group.conditions ?? []) {
				const referenced = elements.findIndex((candidate) => candidate.props?.name === condition.field);
				if (referenced > index) {
					issues.push({
						severity: 'warning',
						message: `"${element.props?.name}" depends on "${condition.field}", which is asked later`,
						elementId: element.id,
					});
				}
			}
		}
	});

	return issues;
}

// readAnswers normalizes the form's raw FormData into comparable answers.
export function readAnswers(form: HTMLFormElement, formBody: FormElementType[]): FormAnswers {
	const answers = Object.fromEntries(new FormData(form).entries()) as FormAnswers;
	for (const element of flattenFormBody(formBody)) {
		const name = element.props?.name as string | undefined;
		if (!name) continue;
		if (element.name === 'togglerInput') answers[name] = answers[name] === 'on';
		if (element.name === 'ratingInput' && answers[name] !== '' && answers[name] !== undefined) answers[name] = Number(answers[name]);
		if (element.name === 'multiSelectInput' && typeof answers[name] === 'string') {
			let values: string[] = [];
			try {
				values = JSON.parse(answers[name] as string);
			} catch {
				values = [];
			}
			// live conditions must see the same answer the submission stores
			if (element.props?.allowOther) {
				values = values.map((item) => (item === '__other__' ? String(answers[`${name}__other`] ?? '') : item)).filter(Boolean);
			}
			answers[name] = values;
		}
	}
	return answers;
}
