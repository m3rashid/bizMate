import { readFileSync } from 'fs';
import path from 'path';
import { describe, expect, it } from 'vitest';
import { FormElementType } from '@/components/apps/forms/renderer/types';
import { evaluateConditionSet, isElementVisible, logicOperators, LogicConditionSet } from './logic';

// The fixture is shared with the Go tests (formLogicConformance_test.go and
// responseValidation_conformance_test.go): one JSON file pins both
// implementations of the form-condition logic.
type ConditionSetCase = {
	name: string;
	set: LogicConditionSet;
	payload: Record<string, unknown>;
	expected: boolean;
	knownDivergence?: boolean;
	tsExpected?: boolean;
	reason?: string;
};

type VisibilityCase = {
	name: string;
	element: { name: string; props: Record<string, unknown> };
	responses: Record<string, unknown>;
	expectedVisible: boolean;
	knownDivergence?: boolean;
	tsExpected?: boolean;
	reason?: string;
};

type FormLogicFixture = { conditionSetCases: ConditionSetCase[]; visibilityCases: VisibilityCase[] };

const fixture: FormLogicFixture = JSON.parse(
	readFileSync(path.resolve(__dirname, '../../../../../../testdata/formLogicCases.json'), 'utf-8')
);

// wantBool picks the documented per-side value of a known divergence, so the
// fixture keeps pinning both implementations instead of dropping the case.
function wantBool(testCase: { name: string; knownDivergence?: boolean; tsExpected?: boolean; reason?: string }, expected: boolean): boolean {
	if (!testCase.knownDivergence) return expected;
	if (testCase.tsExpected === undefined) {
		throw new Error(`case "${testCase.name}" is a known divergence without tsExpected (reason: ${testCase.reason ?? ''})`);
	}
	return testCase.tsExpected;
}

describe('shared form-logic conformance fixture (TS side)', () => {
	it('has cases and covers every LogicOperator', () => {
		expect(fixture.conditionSetCases.length).toBeGreaterThan(0);
		expect(fixture.visibilityCases.length).toBeGreaterThan(0);
		const covered = new Set(
			fixture.conditionSetCases.flatMap((testCase) =>
				testCase.set.groups.flatMap((group) => group.conditions.map((condition) => condition.operator))
			)
		);
		for (const operator of logicOperators) {
			expect(covered.has(operator), `no fixture case for operator "${operator}"`).toBe(true);
		}
	});

	for (const testCase of fixture.conditionSetCases) {
		it(`condition set: ${testCase.name}`, () => {
			const got = evaluateConditionSet(testCase.set, testCase.payload);
			const want = wantBool(testCase, testCase.expected);
			expect(got, testCase.knownDivergence ? `known divergence: ${testCase.reason ?? ''}` : undefined).toBe(want);
		});
	}

	for (const testCase of fixture.visibilityCases) {
		it(`visibility: ${testCase.name}`, () => {
			const got = isElementVisible(testCase.element as unknown as FormElementType, testCase.responses);
			const want = wantBool(testCase, testCase.expectedVisible);
			expect(got, testCase.knownDivergence ? `known divergence: ${testCase.reason ?? ''}` : undefined).toBe(want);
		});
	}
});
