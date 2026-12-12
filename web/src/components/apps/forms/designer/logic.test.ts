import { FormElementType } from '@/components/apps/forms/renderer/types';
import { answerMatches, groupIntoPages, isElementRequired, isElementVisible, nextPageIndex, previousPageIndex, toFormBodyPayload, validateFormBody } from './logic';
import { describe, expect, it } from 'vitest';

function element(name: string, props: Record<string, unknown>): FormElementType {
	return { id: `el-${name}`, name: name as FormElementType['name'], props } as FormElementType;
}

describe('conditional form logic', () => {
	it('matches scalar, boolean and list answers', () => {
		expect(answerMatches('pro', 'pro')).toBe(true);
		expect(answerMatches('pro', 'free')).toBe(false);
		expect(answerMatches(true, 'true')).toBe(true);
		expect(answerMatches(['go', 'ts'], 'ts')).toBe(true);
		expect(answerMatches(['go', 'ts'], 'rust')).toBe(false);
		expect(answerMatches('anything', '')).toBe(true);
		expect(answerMatches('', '')).toBe(false);
		expect(answerMatches(undefined, '')).toBe(false);
	});

	it('shows an element only when its condition matches', () => {
		const conditional = element('input', { name: 'company', showIfField: 'role', showIfValue: 'owner' });
		expect(isElementVisible(conditional, {})).toBe(false);
		expect(isElementVisible(conditional, { role: 'member' })).toBe(false);
		expect(isElementVisible(conditional, { role: 'owner' })).toBe(true);
		expect(isElementVisible(element('input', { name: 'plain' }), {})).toBe(true);
	});

	it('requires a field when the base or conditional requirement applies', () => {
		const base = element('input', { name: 'email', required: true });
		expect(isElementRequired(base, {})).toBe(true);

		const conditional = element('input', { name: 'company', requiredIfField: 'role', requiredIfValue: 'owner' });
		expect(isElementRequired(conditional, { role: 'member' })).toBe(false);
		expect(isElementRequired(conditional, { role: 'owner' })).toBe(true);

		const hidden = element('input', { name: 'company', required: true, showIfField: 'role', showIfValue: 'owner' });
		expect(isElementRequired(hidden, { role: 'member' })).toBe(false);
	});

	it('splits the body into pages and skips hidden elements', () => {
		const pages = groupIntoPages(
			[
				element('input', { name: 'a' }),
				element('pageBreak', { title: 'Second' }),
				element('input', { name: 'b', showIfField: 'a', showIfValue: 'yes' }),
			],
			{ a: 'no' }
		);
		expect(pages).toHaveLength(2);
		expect(pages[0].elements.map((el) => el.props.name)).toEqual(['a']);
		expect(pages[0].pageBreak?.props.title).toBe('Second');
		expect(pages[1].elements).toHaveLength(0);
	});

	it('jumps pages only when the branch condition matches', () => {
		const body = [
			element('input', { name: 'kind' }),
			element('pageBreak', { jumpIfField: 'kind', jumpIfValue: 'business', jumpToPage: 3 }),
			element('input', { name: 'personal' }),
			element('pageBreak', {}),
			element('input', { name: 'company' }),
		];
		const pages = groupIntoPages(body, {});
		expect(nextPageIndex(pages, 0, { kind: 'personal' })).toBe(1);
		expect(nextPageIndex(pages, 0, { kind: 'business' })).toBe(2);
		expect(previousPageIndex(pages, 2)).toBe(1);
	});

	it('never lands on an empty trailing page', () => {
		const pages = groupIntoPages([element('input', { name: 'a' }), element('pageBreak', {})], {});
		expect(nextPageIndex(pages, 0, {})).toBe(0);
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
		expect(validateFormBody([element('input', { name: 'a', showIfField: 'missing' })], t)).toContain('condition');
		expect(validateFormBody([element('input', { name: 'a' }), element('pageBreak', { jumpIfField: 'missing' })], t)).toContain('page jump');
	});
});
