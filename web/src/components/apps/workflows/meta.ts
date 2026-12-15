import { permissionLevelNumberToStringMap, permissionLevelNumbers, permissionObjectTypes } from '@/utils/constants';
import { WorkflowAction, WorkflowActionType, WorkflowConditionSet, WorkflowGraph, WorkflowTriggerType } from '@/utils/types';
import type {
	WorkflowActionList as DomainWorkflowActionList,
	WorkflowConditionSet as DomainWorkflowConditionSet,
	WorkflowGraph as DomainWorkflowGraph,
} from '@/api/generated/domain';
import { TFunction } from 'i18next';

export const triggerOptions = (t: TFunction) =>
	[
		{ value: 'form_response', label: t('Form response') },
		{ value: 'task', label: t('Task activity') },
		{ value: 'calendar_event', label: t('Calendar event') },
		{ value: 'user_joined', label: t('Member joined') },
		{ value: 'invite_accepted', label: t('Invite accepted') },
		{ value: 'schedule', label: t('On a schedule') },
		{ value: 'manual', label: t('Manual run only') },
	] as Array<{ value: WorkflowTriggerType; label: string }>;

// The Go contract types a condition match as string; the builder only knows
// "all"/"any", so normalize at the boundary.
export const toWorkflowConditionSet = (set?: DomainWorkflowConditionSet | null): WorkflowConditionSet => ({
	match: set?.match === 'any' ? 'any' : 'all',
	groups: (set?.groups ?? []).map((group) => ({
		match: group.match === 'any' ? 'any' : 'all',
		conditions: group.conditions,
	})),
});

// The Go contract types action kinds as string; the builder works with the
// action union, so normalize API definitions at the boundary.
export const toWorkflowActions = (actions?: DomainWorkflowActionList | null): WorkflowAction[] =>
	(actions ?? []).map((action) => ({ type: action.type as WorkflowActionType, config: action.config ?? {} }));

export const toWorkflowGraph = (graph?: DomainWorkflowGraph | null): WorkflowGraph => ({
	nodes: (graph?.nodes ?? []).map((node) => ({
		id: node.id,
		type: node.type as WorkflowActionType,
		config: node.config,
		join: node.join === 'any' ? 'any' : node.join === 'all' ? 'all' : undefined,
		position: node.position,
	})),
	edges: (graph?.edges ?? []).map((edge) => ({
		from: edge.from,
		to: edge.to,
		when: edge.when ? toWorkflowConditionSet(edge.when) : undefined,
	})),
});

export const triggerLabel = (t: TFunction, trigger: string) =>
	trigger === 'manual' ? t('Manual') : (triggerOptions(t).find((option) => option.value === trigger)?.label ?? trigger);

export const actionOptions = (t: TFunction, allowBranch = true) =>
	[
		{ value: 'notify', label: t('Send a notification') },
		{ value: 'create_task', label: t('Create a task') },
		{ value: 'create_event', label: t('Create a calendar event') },
		{ value: 'assign_role', label: t('Assign a role') },
		{ value: 'assign_permission', label: t('Grant a permission') },
		{ value: 'webhook', label: t('Call a webhook') },
		{ value: 'delay', label: t('Wait') },
		...(allowBranch ? [{ value: 'branch', label: t('Branch on a condition') }] : []),
		{ value: 'stop', label: t('Stop') },
	] as Array<{ value: WorkflowActionType; label: string }>;

export const actionLabel = (t: TFunction, action: string) => actionOptions(t).find((option) => option.value === action)?.label ?? action;

// One-line summary of what a simulated action would do, from its rendered
// config, instead of dumping raw internals.
export const actionSummary = (action: { type: string; config?: Record<string, unknown> | null; note?: string | null }) => {
	if (action.note) return action.note;
	const config = action.config ?? {};
	return Object.entries(config)
		.filter(
			([, value]) => (typeof value === 'string' && value.trim() !== '') || (Array.isArray(value) && value.length > 0) || typeof value === 'number'
		)
		.map(([key, value]) => `${key}: ${Array.isArray(value) ? value.length : String(value)}`)
		.slice(0, 3)
		.join(' · ');
};

export const runStatusLabel = (t: TFunction, status: string) => {
	switch (status) {
		case 'success':
			return t('Success');
		case 'failed':
			return t('Failed');
		case 'skipped':
			return t('Skipped');
		case 'canceled':
			return t('Canceled');
		case 'waiting':
			return t('Waiting');
		case 'running':
			return t('Running');
		case 'queued':
			return t('Queued');
		default:
			return status;
	}
};

export const operatorOptions = (t: TFunction) => [
	{ value: 'equals', label: t('equals') },
	{ value: 'not_equals', label: t('does not equal') },
	{ value: 'contains', label: t('contains') },
	{ value: 'not_contains', label: t('does not contain') },
	{ value: 'starts_with', label: t('starts with') },
	{ value: 'ends_with', label: t('ends with') },
	{ value: 'gt', label: t('is greater than') },
	{ value: 'gte', label: t('is greater than or equal') },
	{ value: 'lt', label: t('is less than') },
	{ value: 'lte', label: t('is less than or equal') },
	{ value: 'in', label: t('is one of') },
	{ value: 'exists', label: t('exists') },
	{ value: 'not_exists', label: t('does not exist') },
	{ value: 'is_empty', label: t('is empty') },
];

export const operatorsWithoutValue = ['exists', 'not_exists', 'is_empty'];

export const permissionObjectTypeOptions = (t: TFunction) => permissionObjectTypes.map((value) => ({ value, label: t(value) }));

export const permissionLevelOptions = (t: TFunction) =>
	permissionLevelNumbers.map((value) => ({
		value: String(value),
		label: t(permissionLevelNumberToStringMap[value]),
	}));

export const triggerConfigFields: Record<WorkflowTriggerType, string[]> = {
	form_response: ['event', 'form_id', 'form_title', 'response_id', 'response'],
	task: ['event', 'task_id', 'title', 'status', 'priority', 'project_id', 'assignee_ids'],
	calendar_event: ['event', 'event_id', 'name', 'start_time', 'end_time', 'attendee_ids'],
	user_joined: ['user_id', 'email', 'name'],
	invite_accepted: ['invite_id', 'email', 'user_id', 'invited_by_id'],
	schedule: ['scheduled_at'],
	manual: ['triggered_by'],
};

export const samplePayload = (trigger: WorkflowTriggerType): Record<string, string> => {
	switch (trigger) {
		case 'form_response':
			return {
				event: 'created',
				form_title: 'Contact us',
				'response.name': 'Ada',
				'response.email': 'ada@example.com',
			};
		case 'task':
			return {
				event: 'created',
				title: 'Follow up',
				status: 'todo',
				priority: '2',
			};
		case 'calendar_event':
			return {
				event: 'created',
				name: 'Kickoff',
				start_time: new Date().toISOString(),
			};
		case 'user_joined':
			return { name: 'Ada', email: 'ada@example.com' };
		case 'invite_accepted':
			return { email: 'ada@example.com' };
		case 'schedule':
			return { scheduled_at: new Date().toISOString() };
		default:
			return {};
	}
};

// Flattens a trigger payload into dotted sample rows, so the payload of a real
// run can be replayed in the builder's test run.
export const payloadRows = (payload: Record<string, unknown>): Array<{ key: string; value: string }> => {
	const rows: Array<{ key: string; value: string }> = [];
	const walk = (value: unknown, prefix: string) => {
		if (value && typeof value === 'object' && !Array.isArray(value)) {
			for (const [key, child] of Object.entries(value as Record<string, unknown>)) {
				walk(child, prefix ? `${prefix}.${key}` : key);
			}
			return;
		}
		if (!prefix) return;
		rows.push({
			key: prefix,
			value: typeof value === 'string' ? value : JSON.stringify(value ?? null),
		});
	};
	walk(payload, '');
	return rows;
};

// Short human summary of a trigger's config, so two workflows with the same
// trigger type are still distinguishable on a card.
export const triggerSummary = (
	t: TFunction,
	triggerType: WorkflowTriggerType,
	triggerConfig: Record<string, unknown> | undefined,
	formTitle?: string
) => {
	const base = triggerOptions(t).find((option) => option.value === triggerType)?.label ?? triggerType;
	const config = triggerConfig ?? {};
	const event = triggerEventOptions(t).find((option) => option.value === (config.event ?? 'any'))?.label;
	switch (triggerType) {
		case 'form_response':
			return [base, formTitle || t('Any form'), event].filter(Boolean).join(' · ');
		case 'task':
		case 'calendar_event':
			return [base, event].filter(Boolean).join(' · ');
		case 'schedule':
			return [
				base,
				t('every {{count}} minutes', {
					count: Number(config.interval_minutes ?? 60),
				}),
			].join(' · ');
		default:
			return base;
	}
};

export const weekdayOptions = (t: TFunction) =>
	[
		{ value: '1', label: t('Monday') },
		{ value: '2', label: t('Tuesday') },
		{ value: '3', label: t('Wednesday') },
		{ value: '4', label: t('Thursday') },
		{ value: '5', label: t('Friday') },
		{ value: '6', label: t('Saturday') },
		{ value: '7', label: t('Sunday') },
	] as Array<{ value: string; label: string }>;

function timeZoneParts(date: Date, timeZone: string) {
	const parts = new Intl.DateTimeFormat('en-US', {
		timeZone,
		year: 'numeric',
		month: '2-digit',
		day: '2-digit',
		hour: '2-digit',
		minute: '2-digit',
		second: '2-digit',
		hour12: false,
	}).formatToParts(date);
	const get = (type: string) => Number(parts.find((part) => part.type === type)?.value ?? 0);
	return {
		year: get('year'),
		month: get('month'),
		day: get('day'),
		hour: get('hour') % 24,
		minute: get('minute'),
		second: get('second'),
	};
}

// Converts a wall-clock time in a timezone to an instant, correcting for the
// zone offset (and DST) by comparing what the zone shows for the guess.
function zonedTimeToUtc(year: number, month: number, day: number, hour: number, minute: number, timeZone: string) {
	const target = Date.UTC(year, month - 1, day, hour, minute);
	let guess = target;
	for (let i = 0; i < 2; i++) {
		const seen = timeZoneParts(new Date(guess), timeZone);
		guess += target - Date.UTC(seen.year, seen.month - 1, seen.day, seen.hour, seen.minute, seen.second);
	}
	return new Date(guess);
}

function isoWeekday(date: Date, timeZone: string) {
	const short = new Intl.DateTimeFormat('en-US', {
		timeZone,
		weekday: 'short',
	}).format(date);
	return ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'].indexOf(short) + 1;
}

// Next occurrence of a daily/weekly schedule, for the builder preview. Null for
// interval schedules, whose exact time depends on the worker.
export function nextScheduleRun(config: Record<string, unknown>, now: Date = new Date()): Date | null {
	const mode = String(config.mode ?? 'interval');
	if (mode !== 'daily' && mode !== 'weekly') return null;
	const timeZone = String(config.timezone || 'UTC');
	const [rawHour, rawMinute] = String(config.time ?? '09:00')
		.split(':')
		.map(Number);
	const hour = Number.isFinite(rawHour) ? rawHour : 9;
	const minute = Number.isFinite(rawMinute) ? rawMinute : 0;
	const weekday = Number(config.weekday ?? 1);
	const today = timeZoneParts(now, timeZone);

	for (let offset = 0; offset <= 8; offset++) {
		const day = new Date(Date.UTC(today.year, today.month - 1, today.day + offset));
		const candidate = zonedTimeToUtc(day.getUTCFullYear(), day.getUTCMonth() + 1, day.getUTCDate(), hour, minute, timeZone);
		if (candidate <= now) continue;
		if (mode === 'weekly' && isoWeekday(candidate, timeZone) !== weekday) continue;
		return candidate;
	}
	return null;
}

export const triggerEventOptions = (t: TFunction) => [
	{ value: 'any', label: t('Any activity') },
	{ value: 'created', label: t('Created') },
	{ value: 'updated', label: t('Updated') },
	{ value: 'status_changed', label: t('Status changed') },
];
