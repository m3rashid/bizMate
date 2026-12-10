import { setWorkflowEnabled } from './cache';
import { ApiResponse, PaginationResponse, Workflow } from '@/utils/types';
import { describe, expect, it } from 'vitest';

function workflow(id: string, enabled: boolean) {
	return { id, enabled } as Workflow;
}

function page(docs: Workflow[]): ApiResponse<PaginationResponse<Workflow>> {
	return {
		success: true,
		message: '',
		data: { docs, limit: 15, count: docs.length, totalDocs: docs.length, page: 1, hasNextPage: false, hasPreviousPage: false },
	};
}

describe('setWorkflowEnabled', () => {
	it('flips only the matching workflow and keeps the original intact', () => {
		const before = page([workflow('a', true), workflow('b', false)]);
		const after = setWorkflowEnabled(before, 'a', false) as ApiResponse<PaginationResponse<Workflow>>;

		expect(after.data.docs[0].enabled).toBe(false);
		expect(after.data.docs[1].enabled).toBe(false);
		expect(before.data.docs[0].enabled).toBe(true);
	});

	it('passes through values that are not a workflows page', () => {
		expect(setWorkflowEnabled(undefined, 'a', true)).toBe(undefined);
		expect(setWorkflowEnabled({ nope: true }, 'a', true)).toEqual({ nope: true });
	});
});
