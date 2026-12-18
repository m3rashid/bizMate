import { AgentRunDetail } from '@/api/generated/contracts';
import { describe, expect, it } from 'vitest';
import { applyStreamEvent, decodeEventPayload, runDetailToMessages } from './transcript';

let counter = 0;
const makeId = () => `id-${++counter}`;

describe('applyStreamEvent', () => {
	it('coalesces text deltas into one assistant message', () => {
		let messages = applyStreamEvent([], { type: 'text.delta', payload: { text: 'Hel' } }, makeId);
		messages = applyStreamEvent(messages, { type: 'text.delta', payload: { text: 'lo' } }, makeId);
		expect(messages).toHaveLength(1);
		expect(messages[0]).toMatchObject({ role: 'assistant', text: 'Hello' });
	});

	it('keeps appending to the assistant bubble across tool events', () => {
		let messages = applyStreamEvent([], { type: 'text.delta', payload: { text: 'before' } }, makeId);
		messages = applyStreamEvent(messages, { type: 'tool.proposed', payload: { tool: 'create_task' } }, makeId);
		messages = applyStreamEvent(messages, { type: 'tool.result', payload: { tool: 'create_task', result: 'ok' } }, makeId);
		messages = applyStreamEvent(messages, { type: 'text.delta', payload: { text: 'after' } }, makeId);
		expect(messages.filter((message) => message.role === 'assistant')).toHaveLength(1);
		expect(messages.find((message) => message.role === 'assistant')?.text).toBe('beforeafter');
	});

	it('starts a new assistant bubble after a user message', () => {
		let messages = applyStreamEvent([], { type: 'text.delta', payload: { text: 'first' } }, makeId);
		messages = [...messages, { id: makeId(), role: 'user' as const, text: 'next question' }];
		messages = applyStreamEvent(messages, { type: 'text.delta', payload: { text: 'second' } }, makeId);
		expect(messages.filter((message) => message.role === 'assistant').map((message) => message.text)).toEqual(['first', 'second']);
	});

	it('records approvals and failures', () => {
		let messages = applyStreamEvent([], { type: 'approval.required', payload: { tool: 'delete_task', approvalId: 'a1' } }, makeId);
		messages = applyStreamEvent(messages, { type: 'run.failed', payload: { code: 'budget' } }, makeId);
		expect(messages[0]).toMatchObject({ role: 'tool', toolName: 'delete_task', approvalId: 'a1' });
		expect(messages[1]).toMatchObject({ role: 'error', text: 'Run failed: budget' });
	});

	it('settles an approval when its decision arrives', () => {
		let messages = applyStreamEvent([], { type: 'approval.required', payload: { tool: 'delete_task', approvalId: 'a1' } }, makeId);
		expect(messages[0]).toMatchObject({ approvalStatus: 'pending' });

		messages = applyStreamEvent(messages, { type: 'approval.decided', payload: { approvalId: 'a1', decision: 'approved' } }, makeId);
		expect(messages[0]).toMatchObject({ approvalStatus: 'approved' });

		messages = applyStreamEvent(messages, { type: 'approval.decided', payload: { approvalId: 'other', decision: 'rejected' } }, makeId);
		expect(messages[0]).toMatchObject({ approvalStatus: 'approved' });
	});

	it('keeps the tool link on the result message', () => {
		const messages = applyStreamEvent(
			[],
			{ type: 'tool.result', payload: { tool: 'forms.create', result: 'Created form', link: '/app/w/forms/1/designer' } },
			makeId
		);
		expect(messages[0]).toMatchObject({ link: '/app/w/forms/1/designer' });
	});

	it('ignores events that carry no message', () => {
		const messages = [{ id: 'm1', role: 'user' as const, text: 'hi' }];
		expect(applyStreamEvent(messages, { type: 'usage', payload: {} }, makeId)).toBe(messages);
		expect(applyStreamEvent(messages, { type: 'run.completed', payload: {} }, makeId)).toBe(messages);
	});
});

describe('decodeEventPayload', () => {
	it('decodes the base64 JSON of a stored event', () => {
		const json = JSON.stringify({ text: 'hello ✓' });
		const base64 = btoa(String.fromCharCode(...new TextEncoder().encode(json)));
		expect(decodeEventPayload(base64)).toEqual({ text: 'hello ✓' });
	});

	it('falls back to an empty object on garbage', () => {
		expect(decodeEventPayload('%%%')).toEqual({});
	});
});

describe('runDetailToMessages', () => {
	it('starts from the prompt and folds every stored event', () => {
		const encode = (payload: unknown) => btoa(String.fromCharCode(...new TextEncoder().encode(JSON.stringify(payload))));
		const detail = {
			run: { prompt: 'Create a task' },
			events: [
				{ seq: 1, type: 'text.delta', payload: encode({ text: 'On ' }) },
				{ seq: 2, type: 'text.delta', payload: encode({ text: 'it.' }) },
				{ seq: 3, type: 'tool.result', payload: encode({ tool: 'create_task', result: 'ok' }) },
			],
		} as unknown as AgentRunDetail;

		const messages = runDetailToMessages(detail, makeId);
		expect(messages[0]).toMatchObject({ role: 'user', text: 'Create a task' });
		expect(messages[1]).toMatchObject({ role: 'assistant', text: 'On it.' });
		expect(messages[2]).toMatchObject({ role: 'tool', toolName: 'create_task' });
	});
});
