import { AgentRunDetail, AgentStreamEvent } from '@/api/generated/contracts';

export type AgentChatMessage = {
	id: string;
	role: 'user' | 'assistant' | 'tool' | 'error';
	text: string;
	toolName?: string;
	approvalId?: string;
	// approvalStatus is kept on the message, not the component: a replay or refetch rebuilds it from the events
	approvalStatus?: 'pending' | 'approved' | 'rejected' | 'canceled';
	link?: string;
};

export function newId() {
	if (typeof crypto !== 'undefined' && crypto.randomUUID) return crypto.randomUUID();
	return Math.random().toString(36).slice(2);
}

function appendAssistantText(messages: AgentChatMessage[], text: string, makeId: () => string): AgentChatMessage[] {
	// deltas of one run belong to the last assistant bubble, even across tool events
	let index = -1;
	for (let i = messages.length - 1; i >= 0; i--) {
		if (messages[i].role === 'user') break;
		if (messages[i].role === 'assistant') {
			index = i;
			break;
		}
	}
	if (index < 0) return [...messages, { id: makeId(), role: 'assistant', text }];
	return messages.map((message, i) => (i === index ? { ...message, text: message.text + text } : message));
}

// Folds one run event into the transcript. Pure, so the live SSE stream and a
// replayed history produce the same messages.
export function applyStreamEvent(
	messages: AgentChatMessage[],
	event: Pick<AgentStreamEvent, 'type' | 'payload'>,
	makeId: () => string = newId
): AgentChatMessage[] {
	const payload = (event.payload ?? {}) as Record<string, unknown>;

	switch (event.type) {
		case 'text.delta': {
			const text = String(payload.text ?? '');
			if (!text) return messages;
			return appendAssistantText(messages, text, makeId);
		}
		case 'tool.proposed':
			return [...messages, { id: makeId(), role: 'tool', toolName: String(payload.tool ?? ''), text: 'running…' }];
		case 'approval.required':
			return [
				...messages,
				{
					id: makeId(),
					role: 'tool',
					toolName: String(payload.tool ?? ''),
					text: 'Approval required',
					approvalId: String(payload.approvalId ?? ''),
					approvalStatus: 'pending',
				},
			];
		case 'approval.decided': {
			const approvalId = String(payload.approvalId ?? '');
			const approvalStatus = payload.decision === 'approved' ? 'approved' : payload.decision === 'rejected' ? 'rejected' : 'canceled';
			return messages.map((message) => (message.approvalId === approvalId ? { ...message, approvalStatus } : message));
		}
		case 'tool.result':
			return [
				...messages,
				{
					id: makeId(),
					role: 'tool',
					toolName: String(payload.tool ?? ''),
					text: String(payload.result ?? ''),
					link: payload.link ? String(payload.link) : undefined,
				},
			];
		case 'budget.warning':
			return [...messages, { id: makeId(), role: 'tool', toolName: 'Budget', text: '80% of the allowance is used' }];
		case 'run.failed': {
			const code = payload.code ? String(payload.code) : '';
			return [...messages, { id: makeId(), role: 'error', text: code ? `Run failed: ${code}` : 'Run failed' }];
		}
		default:
			return messages;
	}
}

// stored event payloads are []byte, so the JSON API returns them base64-encoded
export function decodeEventPayload(payload: string): unknown {
	try {
		const binary = atob(payload);
		const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
		return JSON.parse(new TextDecoder().decode(bytes));
	} catch {
		return {};
	}
}

// rebuilds a past run's transcript from its stored events
export function runDetailToMessages(detail: AgentRunDetail, makeId: () => string = newId): AgentChatMessage[] {
	let messages: AgentChatMessage[] = detail.run.prompt ? [{ id: makeId(), role: 'user', text: detail.run.prompt }] : [];
	for (const event of detail.events) {
		messages = applyStreamEvent(messages, { type: event.type, payload: decodeEventPayload(event.payload) }, makeId);
	}
	return messages;
}
