import { permissionLevelNumberToStringMap, permissionLevelNumbers, permissionObjectTypes } from '@/utils/constants';
import { WorkflowActionType, WorkflowTriggerType } from '@/utils/types';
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

export const runStatusLabel = (t: TFunction, status: string) => {
	switch (status) {
		case 'success':
			return t('Success');
		case 'failed':
			return t('Failed');
		case 'skipped':
			return t('Skipped');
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
			return { event: 'created', form_title: 'Contact us', 'response.name': 'Ada', 'response.email': 'ada@example.com' };
		case 'task':
			return { event: 'created', title: 'Follow up', status: 'todo', priority: '2' };
		case 'calendar_event':
			return { event: 'created', name: 'Kickoff', start_time: new Date().toISOString() };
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
			return [base, t('every {{count}} minutes', { count: Number(config.interval_minutes ?? 60) })].join(' · ');
		default:
			return base;
	}
};

export const triggerEventOptions = (t: TFunction) => [
	{ value: 'any', label: t('Any activity') },
	{ value: 'created', label: t('Created') },
	{ value: 'updated', label: t('Updated') },
	{ value: 'status_changed', label: t('Status changed') },
];
