import { parseFormFields } from './parseFormResponseFields';
import { describe, expect, it } from 'vitest';

describe('parseFormFields', () => {
	it('includes fields nested inside layout elements', () => {
		const fields = parseFormFields([
			{
				id: 'layout',
				name: 'container',
				props: {},
				children: [{ id: 'question', name: 'input', props: { name: 'nested', label: 'Nested question' } }],
			},
		] as any);

		expect(fields.nested).toEqual(['Nested question', false, false]);
	});
});
