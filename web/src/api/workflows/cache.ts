import { ApiResponse, PaginationResponse, Workflow } from '@/utils/types';

// Flips one workflow's enabled flag in every cached workflows page, leaving
// the rest (and the original object) untouched.
export function setWorkflowEnabled(data: unknown, workflowId: string, enabled: boolean): unknown {
	const page = data as ApiResponse<PaginationResponse<Workflow>> | undefined;
	if (!page?.data?.docs) return data;
	return {
		...page,
		data: {
			...page.data,
			docs: page.data.docs.map((workflow) => (workflow.id === workflowId ? { ...workflow, enabled } : workflow)),
		},
	};
}
