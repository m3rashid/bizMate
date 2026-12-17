import type { WorkflowAction, WorkflowConditionSet, WorkflowGraph, WorkflowTriggerType } from '@/utils/types';

export type BuilderState = {
	name: string;
	description: string;
	enabled: boolean;
	triggerType: WorkflowTriggerType;
	triggerConfig: Record<string, unknown>;
	conditions: WorkflowConditionSet;
	actions: WorkflowAction[];
	graph: WorkflowGraph;
};

export function graphHasNodes(graph: WorkflowGraph | undefined) {
	return (graph?.nodes ?? []).length > 0;
}

// mirrors server rules so the builder marks the offending field before submit; errors are translation keys by path
export function collectBuilderErrors(form: BuilderState): Record<string, string> {
	const errors: Record<string, string> = {};
	if (!form.name.trim()) errors.name = 'Name is required';
	if (form.actions.length === 0 && !graphHasNodes(form.graph)) errors.actions = 'Add at least one action';
	if (form.actions.length > 0 && graphHasNodes(form.graph)) errors.actions = 'Use either the action list or the graph, not both';
	if (form.triggerType === 'form_response' && form.triggerConfig.form_id === undefined) {
		errors.trigger = 'Choose a form, or explicitly choose Any form';
	}
	if (form.triggerType === 'schedule') {
		const mode = String(form.triggerConfig.mode ?? 'interval');
		if (mode === 'daily' || mode === 'weekly') {
			if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(String(form.triggerConfig.time ?? '09:00'))) errors.trigger = 'Time must be HH:MM';
			const timezone = String(form.triggerConfig.timezone ?? '');
			if (timezone && !isValidTimeZone(timezone)) errors.trigger = 'Unknown timezone';
			if (mode === 'weekly') {
				const weekday = Number(form.triggerConfig.weekday ?? 1);
				if (weekday < 1 || weekday > 7) errors.trigger = 'Pick a weekday';
			}
		}
	}
	validateConditionSet(form.conditions, 'conditions', errors);
	form.actions.forEach((action, index) => validateActionFields(action, `actions.${index}`, errors));
	return errors;
}

export function isValidTimeZone(timeZone: string) {
	try {
		new Intl.DateTimeFormat(undefined, { timeZone });
		return true;
	} catch {
		return false;
	}
}

function validateConditionSet(set: WorkflowConditionSet | undefined, prefix: string, errors: Record<string, string>) {
	(set?.groups ?? []).forEach((group, groupIndex) => {
		(group.conditions ?? []).forEach((condition, conditionIndex) => {
			if (!condition.field.trim()) errors[`${prefix}.${groupIndex}.${conditionIndex}`] = 'Field is required';
		});
	});
}

function validateActionFields(action: WorkflowAction, prefix: string, errors: Record<string, string>) {
	switch (action.type) {
		case 'webhook': {
			const url = String(action.config.url ?? '');
			if (!url.startsWith('http://') && !url.startsWith('https://')) errors[prefix] = 'Webhook URL must start with http:// or https://';
			break;
		}
		case 'delay':
			if (Number(action.config.minutes ?? 0) <= 0) errors[prefix] = 'Wait needs at least one minute';
			break;
		case 'create_task':
			if (!String(action.config.title ?? '').trim()) errors[prefix] = 'Task title is required';
			break;
		case 'create_event': {
			if (!String(action.config.start_time ?? '').trim()) errors[prefix] = 'Start time is required';
			const timezone = String(action.config.timezone ?? '');
			if (timezone && !isValidTimeZone(timezone)) errors[prefix] = 'Unknown timezone';
			break;
		}
		case 'branch': {
			const condition = action.config.condition as WorkflowConditionSet | undefined;
			validateConditionSet({ match: condition?.match ?? 'all', groups: condition?.groups ?? [] }, `${prefix}.condition`, errors);
			([action.config.then, action.config.else] as unknown[]).forEach((list, side) => {
				if (!Array.isArray(list)) return;
				(list as WorkflowAction[]).forEach((nested, index) =>
					validateActionFields(nested, `${prefix}.${side === 0 ? 'then' : 'else'}.${index}`, errors)
				);
			});
			break;
		}
	}
}
