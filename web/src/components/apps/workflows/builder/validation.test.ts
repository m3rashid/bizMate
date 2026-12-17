import { BuilderState, collectBuilderErrors, graphHasNodes, isValidTimeZone } from './validation';
import type { WorkflowAction } from '@/utils/types';
import { describe, expect, it } from 'vitest';

function state(overrides: Partial<BuilderState> = {}): BuilderState {
	return {
		name: '',
		description: '',
		enabled: true,
		triggerType: 'manual',
		triggerConfig: {},
		conditions: { match: 'all', groups: [] },
		actions: [],
		graph: { nodes: [], edges: [] },
		...overrides,
	} as BuilderState;
}

function action(type: string, config: Record<string, unknown> = {}): WorkflowAction {
	return { id: type, type, config } as unknown as WorkflowAction;
}

describe('graphHasNodes', () => {
	it('is false for an empty or missing graph', () => {
		expect(graphHasNodes(undefined)).toBe(false);
		expect(graphHasNodes({ nodes: [], edges: [] })).toBe(false);
	});

	it('is true when a node exists', () => {
		expect(graphHasNodes({ nodes: [{ id: 'n1' }], edges: [] } as never)).toBe(true);
		expect(graphHasNodes({ nodes: [], edges: [{ id: 'e1' }] } as never)).toBe(false);
	});
});

describe('isValidTimeZone', () => {
	it('accepts a real IANA zone and rejects nonsense', () => {
		expect(isValidTimeZone('Asia/Kolkata')).toBe(true);
		expect(isValidTimeZone('Mars/Olympus')).toBe(false);
	});
});

describe('collectBuilderErrors', () => {
	it('requires a name and an action', () => {
		const errors = collectBuilderErrors(state());
		expect(errors.name).toBe('Name is required');
		expect(errors.actions).toBe('Add at least one action');
	});

	it('refuses both an action list and a graph', () => {
		const errors = collectBuilderErrors(state({ name: 'wf', actions: [action('notify')], graph: { nodes: [{ id: 'n1' }], edges: [] } as never }));
		expect(errors.actions).toBe('Use either the action list or the graph, not both');
	});

	it('validates schedule fields', () => {
		const errors = collectBuilderErrors(
			state({ name: 'wf', actions: [action('notify')], triggerType: 'schedule', triggerConfig: { mode: 'daily', time: '25:00', timezone: 'Nowhere/Nope' } })
		);
		expect(errors.trigger).toBe('Unknown timezone');
	});

	it('validates nested branch actions and condition fields', () => {
		const errors = collectBuilderErrors(
			state({
				name: 'wf',
				actions: [action('branch', { then: [action('webhook', { url: 'ftp://nope' })], else: [] })],
				conditions: { match: 'all', groups: [{ match: 'all', conditions: [{ field: '', operator: 'equals', value: '' }] }] } as never,
			})
		);
		expect(errors['actions.0.then.0']).toBe('Webhook URL must start with http:// or https://');
		expect(errors['conditions.0.0']).toBe('Field is required');
	});
});
