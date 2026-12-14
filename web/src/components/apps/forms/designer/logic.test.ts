import { FormElementType } from '@/components/apps/forms/renderer/types';
import fixtures from './logicFixtures.json';
import {
	FormAnswers,
	evaluateConditionSet,
	groupIntoPages,
	isElementRequired,
	isElementVisible,
	lintLogic,
	nextPageIndex,
	previousPageIndex,
	resolvePageIndex,
	toFormBodyPayload,
	validateFormBody,
} from './logic';
import { describe, expect, it } from 'vitest';

type FixtureBody = { id: string; name: string; props: Record<string, unknown> }[];

function body(elements: FixtureBody): FormElementType[] {
	return elements as unknown as FormElementType[];
}

function element(name: string, props: Record<string, unknown>): FormElementType {
	return { id: `el-${name}`, name: name as FormElementType['name'], props } as FormElementType;
}

// the same fixture file drives the Go tests: one behavior, two implementations
describe('shared logic fixtures', () => {
	for (const testCase of fixtures.visibility) {
		it(testCase.name, () => {
			const answers = testCase.answers as FormAnswers;
			const target = body(testCase.body).find((item) => item.props?.name === testCase.field);
			expect(isElementVisible(target as FormElementType, answers)).toBe(testCase.expect);
		});
	}

	for (const testCase of fixtures.required) {
		it(testCase.name, () => {
			const answers = testCase.answers as FormAnswers;
			const target = body(testCase.body).find((item) => item.props?.name === testCase.field);
			expect(isElementRequired(target as FormElementType, answers)).toBe(testCase.expect);
		});
	}

	for (const testCase of fixtures.pages) {
		it(testCase.name, () => {
			const answers = testCase.answers as FormAnswers;
			const pages = groupIntoPages(body(testCase.body));
			expect(nextPageIndex(pages, testCase.from, answers)).toBe(testCase.expect);
		});
	}
});

describe('conditional form logic', () => {
	it('evaluates nested all and any groups', () => {
		const set = {
			match: 'all' as const,
			groups: [
				{
					match: 'any' as const,
					conditions: [
						{ field: 'role', operator: 'equals' as const, value: 'owner' },
						{ field: 'role', operator: 'equals' as const, value: 'admin' },
					],
				},
				{ match: 'all' as const, conditions: [{ field: 'amount', operator: 'gt' as const, value: 1000 }] },
			],
		};
		expect(evaluateConditionSet(set, { role: 'admin', amount: 1500 })).toBe(true);
		expect(evaluateConditionSet(set, { role: 'admin', amount: 10 })).toBe(false);
		expect(evaluateConditionSet(set, { role: 'member', amount: 1500 })).toBe(false);
		// no groups means always true
		expect(evaluateConditionSet({ match: 'all', groups: [] }, {})).toBe(true);
	});

	it('keeps page numbers stable when fields hide', () => {
		const pages = groupIntoPages([element('input', { name: 'a' }), element('pageBreak', { title: 'Second' }), element('input', { name: 'b' })]);
		expect(pages).toHaveLength(2);
		expect(pages[0].elements.map((el) => el.props.name)).toEqual(['a']);
		expect(pages[1].elements.map((el) => el.props.name)).toEqual(['b']);
	});

	it('resolves to the first displayable page', () => {
		const pages = groupIntoPages([
			element('input', { name: 'a' }),
			element('pageBreak', {
				logic: { show: { match: 'all', groups: [{ match: 'all', conditions: [{ field: 'a', operator: 'equals', value: 'show' }] }] } },
			}),
			element('input', { name: 'b' }),
			element('pageBreak', {}),
			element('input', { name: 'c' }),
		]);
		expect(resolvePageIndex(pages, 0, { a: 'skip' })).toBe(1);
		expect(resolvePageIndex(pages, 0, { a: 'show' })).toBe(0);
	});

	it('walks back only through displayable pages', () => {
		const pages = groupIntoPages([
			element('input', { name: 'a' }),
			element('pageBreak', {}),
			element('input', { name: 'b' }),
			element('pageBreak', {
				logic: { show: { match: 'all', groups: [{ match: 'all', conditions: [{ field: 'a', operator: 'equals', value: 'show' }] }] } },
			}),
			element('input', { name: 'c' }),
		]);
		expect(previousPageIndex(pages, 2, { a: 'skip' })).toBe(0);
		expect(previousPageIndex(pages, 2, { a: 'show' })).toBe(1);
	});

	it('normalizes required to a boolean when building the save payload', () => {
		const payload = toFormBodyPayload([
			element('input', { name: 'a', required: 'on' }),
			element('input', { name: 'b', required: true }),
			element('input', { name: 'c', required: 'off' }),
			element('input', { name: 'd' }),
		]);
		expect(payload[0].props.required).toBe(true);
		expect(payload[1].props.required).toBe(true);
		expect(payload[2].props.required).toBe(false);
		expect(payload[3].props.required).toBeUndefined();
	});

	it('validates the designer body before saving', () => {
		const t = (key: string) => key;
		expect(validateFormBody([element('input', { name: 'a' })], t)).toBeNull();
		expect(validateFormBody([element('input', { name: 'a' }), element('input', { name: 'a' })], t)).toContain('unique');
		expect(validateFormBody([element('input', { label: 'x' })], t)).toBe('Every input needs a name');
		expect(validateFormBody([element('singleSelectInput', { name: 's', options: [] })], t)).toContain('option');
		const missingField = element('input', {
			name: 'a',
			logic: { show: { match: 'all', groups: [{ match: 'all', conditions: [{ field: 'missing', operator: 'equals', value: 'x' }] }] } },
		});
		expect(validateFormBody([missingField], t)).toContain('condition');
		const badTarget = [
			element('input', { name: 'a' }),
			element('pageBreak', { logic: { jumps: [{ condition: { match: 'all', groups: [] }, target: 5 }] } }),
		];
		expect(validateFormBody(badTarget, t)).toContain('jump');
	});

	it('lints circular references and contradictory conditions', () => {
		const circular = [
			element('input', {
				name: 'a',
				logic: { show: { match: 'all', groups: [{ match: 'all', conditions: [{ field: 'b', operator: 'exists' }] }] } },
			}),
			element('input', {
				name: 'b',
				logic: { show: { match: 'all', groups: [{ match: 'all', conditions: [{ field: 'a', operator: 'exists' }] }] } },
			}),
		];
		expect(lintLogic(circular).some((issue) => issue.message.includes('Circular'))).toBe(true);

		const contradiction = [
			element('input', { name: 'a' }),
			element('input', {
				name: 'b',
				logic: {
					show: {
						match: 'all',
						groups: [
							{
								match: 'all',
								conditions: [
									{ field: 'a', operator: 'equals', value: 'x' },
									{ field: 'a', operator: 'not_equals', value: 'x' },
								],
							},
						],
					},
				},
			}),
		];
		expect(lintLogic(contradiction).some((issue) => issue.message.includes('never match'))).toBe(true);

		const alwaysTrue = [element('input', { name: 'a', logic: { show: { match: 'all', groups: [] } } })];
		expect(lintLogic(alwaysTrue).some((issue) => issue.message.includes('always true'))).toBe(true);

		const laterDependency = [
			element('input', {
				name: 'a',
				logic: { show: { match: 'all', groups: [{ match: 'all', conditions: [{ field: 'b', operator: 'exists' }] }] } },
			}),
			element('input', { name: 'b' }),
		];
		expect(lintLogic(laterDependency).some((issue) => issue.message.includes('later'))).toBe(true);
	});
});
