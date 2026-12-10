'use client';

import { ActionListEditor } from './actionEditor';
import { ConditionSetEditor } from './conditionEditor';
import { nextScheduleRun, samplePayload, triggerConfigFields, triggerEventOptions, triggerOptions, weekdayOptions } from './meta';
import { apiClient } from '@/api/config';
import { queryKeys } from '@/api/queryKeys';
import { useCreateWorkflowMutation, useTestWorkflowMutation, useUpdateWorkflowMutation } from '@/api/workflows/client';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { Modal } from '@/components/lib/modal';
import { ModalFooter } from '@/components/lib/modalFooter';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import {
	ApiResponse,
	Form,
	PaginationResponse,
	Workflow,
	WorkflowAction,
	WorkflowConditionSet,
	WorkflowTemplate,
	WorkflowTestResult,
	WorkflowTriggerType,
} from '@/utils/types';
import PlusIcon from '@heroicons/react/24/outline/PlusIcon';
import TrashIcon from '@heroicons/react/24/outline/TrashIcon';
import { useQuery } from '@tanstack/react-query';
import { FormEvent, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

type BuilderState = {
	name: string;
	description: string;
	enabled: boolean;
	triggerType: WorkflowTriggerType;
	triggerConfig: Record<string, unknown>;
	conditions: WorkflowConditionSet;
	actions: WorkflowAction[];
};

const emptyState: BuilderState = {
	name: '',
	description: '',
	enabled: true,
	// nothing fires until the user picks a real trigger
	triggerType: 'manual',
	triggerConfig: {},
	conditions: { match: 'all', groups: [] },
	actions: [],
};

export function WorkflowBuilder(props: {
	open: boolean;
	setOpen: (open: boolean) => void;
	workspaceId: string;
	workflow?: Workflow | null;
	template?: WorkflowTemplate | null;
	onSaved?: (workflow: Workflow) => void;
}) {
	const { t } = useTranslation();
	const [form, setForm] = useState<BuilderState>(emptyState);
	const [initialForm, setInitialForm] = useState(() => JSON.stringify(emptyState));
	// per-trigger config kept aside while another trigger type is active
	const [triggerConfigs, setTriggerConfigs] = useState<Record<string, Record<string, unknown>>>({});
	const [discardOpen, setDiscardOpen] = useState(false);
	const [sample, setSample] = useState<Array<{ key: string; value: string }>>([]);
	const [testResult, setTestResult] = useState<WorkflowTestResult | null>(null);
	const { data: forms } = useQuery({
		queryKey: [queryKeys.forms, props.workspaceId, 'picker'],
		queryFn: () => apiClient<ApiResponse<PaginationResponse<Form>>>(`/${props.workspaceId}/forms/all?page=1&limit=100`),
		enabled: props.open,
	});

	useEffect(() => {
		if (!props.open) return;
		const wf = props.workflow;
		const template = props.template;
		const next = wf
			? {
					name: wf.name,
					description: wf.description || '',
					enabled: wf.enabled,
					triggerType: wf.trigger_type,
					triggerConfig: wf.trigger_config || {},
					conditions: { match: wf.conditions?.match || 'all', groups: wf.conditions?.groups ?? [] },
					actions: wf.actions ?? [],
				}
			: template
				? {
						name: template.name,
						description: template.description,
						// a template is a starting point, never a live automation
						enabled: false,
						triggerType: template.trigger_type,
						triggerConfig: template.trigger_config || {},
						conditions: { match: template.conditions?.match || 'all', groups: template.conditions?.groups ?? [] },
						actions: template.actions ?? [],
					}
				: emptyState;
		setForm(next);
		setInitialForm(JSON.stringify(next));
		setTriggerConfigs({ [next.triggerType]: next.triggerConfig });
		setDiscardOpen(false);
		setTestResult(null);
		setSample(sampleRows(wf?.trigger_type ?? template?.trigger_type ?? 'form_response'));
	}, [props.open, props.workflow, props.template]);

	const isDirty = JSON.stringify(form) !== initialForm;

	// Every close path (X, Escape, backdrop) goes through the Modal's setOpen,
	// so guarding here covers them all; saving closes the parent directly.
	function requestClose(open: boolean) {
		if (open) {
			props.setOpen(true);
			return;
		}
		if (isDirty) {
			setDiscardOpen(true);
			return;
		}
		props.setOpen(false);
	}

	const { mutate: createWorkflow, isPending: creating } = useCreateWorkflowMutation(props.workspaceId, {
		onSuccess: (wf) => {
			props.setOpen(false);
			props.onSaved?.(wf);
		},
	});
	const { mutate: updateWorkflow, isPending: updating } = useUpdateWorkflowMutation(props.workspaceId, {
		onSuccess: (wf) => {
			props.setOpen(false);
			props.onSaved?.(wf);
		},
	});
	const { mutate: testWorkflow, isPending: testing } = useTestWorkflowMutation(props.workspaceId, {
		onSuccess: setTestResult,
	});

	function set<K extends keyof BuilderState>(key: K, value: BuilderState[K]) {
		setForm((prev) => ({ ...prev, [key]: value }));
	}

	function setTrigger(trigger: WorkflowTriggerType) {
		setTriggerConfigs((prev) => ({ ...prev, [form.triggerType]: form.triggerConfig }));
		setForm((prev) => ({ ...prev, triggerType: trigger, triggerConfig: triggerConfigs[trigger] ?? {} }));
		setSample(sampleRows(trigger));
		setTestResult(null);
	}

	function setScheduleMode(mode: string) {
		setTriggerConfig('mode', mode);
		if (mode !== 'interval' && form.triggerConfig.timezone === undefined) {
			setTriggerConfig('timezone', Intl.DateTimeFormat().resolvedOptions().timeZone);
		}
	}

	function setTriggerConfig(key: string, value: unknown) {
		setForm((prev) => {
			const next = { ...prev.triggerConfig };
			if (value === undefined) delete next[key];
			else next[key] = value;
			return { ...prev, triggerConfig: next };
		});
	}

	function handleSubmit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		if (!form.name.trim()) {
			toast.error(t('Workflow name is required'));
			return;
		}
		if (form.actions.length === 0) {
			toast.error(t('Add at least one action'));
			return;
		}
		if (form.triggerType === 'form_response' && form.triggerConfig.form_id === undefined) {
			toast.error(t('Choose a form, or explicitly choose Any form'));
			return;
		}
		const body = {
			name: form.name.trim(),
			description: form.description,
			enabled: form.enabled,
			trigger_type: form.triggerType,
			trigger_config: form.triggerConfig,
			conditions: form.conditions,
			actions: form.actions,
		};
		if (props.workflow) updateWorkflow({ ...body, id: props.workflow.id });
		else createWorkflow(body);
	}

	function runTest() {
		testWorkflow({
			triggerType: form.triggerType,
			triggerConfig: form.triggerConfig,
			conditions: form.conditions,
			actions: form.actions,
			triggerPayload: pairsToPayload(sample),
		});
	}

	const scheduleMode = String(form.triggerConfig.mode ?? 'interval');
	const scheduleTimeZone = String(form.triggerConfig.timezone || 'UTC');
	const nextRun = nextScheduleRun(form.triggerConfig);

	const formOptions = [
		{ value: '', label: t('Select a form') },
		{ value: 'any', label: t('Any form') },
		...((forms?.data?.docs ?? []).map((item) => ({ value: item.id, label: item.title })) as Array<{ value: string; label: string }>),
	];

	return (
		<>
			<Modal open={props.open} setOpen={requestClose} title={props.workflow ? t('Edit workflow') : t('New workflow')} className='max-w-3xl'>
				<form className='flex h-full max-h-[80vh] flex-col gap-5 overflow-y-auto p-4' onSubmit={handleSubmit}>
					<div className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
						<Input name='name' label={t('Name')} required value={form.name} onChange={(e) => set('name', e.target.value)} />
						<div className='flex items-center gap-3 pt-6'>
							<label className='flex items-center gap-2 text-sm'>
								<input type='checkbox' checked={form.enabled} onChange={(e) => set('enabled', e.target.checked)} className='h-4 w-4' />
								{t('Enabled')}
							</label>
						</div>
						<div className='sm:col-span-2'>
							<TextAreaInput
								name='description'
								label={t('Description')}
								rows={2}
								value={form.description}
								onChange={(e) => set('description', e.target.value)}
							/>
						</div>
					</div>

					<section className='flex flex-col gap-3'>
						<h3 className='text-base font-semibold'>{t('Trigger')}</h3>
						<div className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
							<SingleSelectInput
								name='trigger'
								label={t('Starts when')}
								value={form.triggerType}
								options={triggerOptions(t)}
								onChange={(value) => setTrigger(value as WorkflowTriggerType)}
							/>
							{form.triggerType === 'form_response' ? (
								<SingleSelectInput
									name='form_id'
									label={t('Form')}
									value={
										form.triggerConfig.form_id === undefined ? '' : form.triggerConfig.form_id === '' ? 'any' : String(form.triggerConfig.form_id)
									}
									options={formOptions}
									onChange={(value) => setTriggerConfig('form_id', value === 'any' ? '' : value === '' ? undefined : value)}
								/>
							) : null}
							{form.triggerType === 'form_response' ? (
								<SingleSelectInput
									name='form-event'
									label={t('Activity')}
									value={String(form.triggerConfig.event ?? 'any')}
									options={triggerEventOptions(t).filter((option) => option.value !== 'status_changed')}
									onChange={(value) => setTriggerConfig('event', value)}
								/>
							) : null}
							{form.triggerType === 'task' ? (
								<SingleSelectInput
									name='task-event'
									label={t('Activity')}
									value={String(form.triggerConfig.event ?? 'any')}
									options={triggerEventOptions(t)}
									onChange={(value) => setTriggerConfig('event', value)}
								/>
							) : null}
							{form.triggerType === 'calendar_event' ? (
								<SingleSelectInput
									name='calendar-event'
									label={t('Activity')}
									value={String(form.triggerConfig.event ?? 'any')}
									options={triggerEventOptions(t).filter((option) => option.value !== 'status_changed')}
									onChange={(value) => setTriggerConfig('event', value)}
								/>
							) : null}
							{form.triggerType === 'schedule' ? (
								<>
									<SingleSelectInput
										name='schedule-mode'
										label={t('Repeat')}
										value={scheduleMode}
										options={[
											{ value: 'interval', label: t('Every N minutes') },
											{ value: 'daily', label: t('Daily') },
											{ value: 'weekly', label: t('Weekly') },
										]}
										onChange={setScheduleMode}
									/>
									{scheduleMode === 'interval' ? (
										<Input
											name='interval_minutes'
											type='number'
											min={5}
											label={t('Every N minutes')}
											value={String(form.triggerConfig.interval_minutes ?? 60)}
											onChange={(e) => setTriggerConfig('interval_minutes', Number(e.target.value))}
										/>
									) : (
										<>
											<Input
												name='schedule-time'
												type='time'
												label={t('At')}
												value={String(form.triggerConfig.time ?? '09:00')}
												onChange={(e) => setTriggerConfig('time', e.target.value)}
											/>
											{scheduleMode === 'weekly' ? (
												<SingleSelectInput
													name='schedule-weekday'
													label={t('On')}
													value={String(form.triggerConfig.weekday ?? 1)}
													options={weekdayOptions(t)}
													onChange={(value) => setTriggerConfig('weekday', Number(value))}
												/>
											) : null}
											<Input
												name='schedule-timezone'
												label={t('Timezone')}
												placeholder='Asia/Kolkata'
												value={String(form.triggerConfig.timezone ?? '')}
												onChange={(e) => setTriggerConfig('timezone', e.target.value)}
											/>
										</>
									)}
									{nextRun ? (
										<p className='text-xs text-disabled sm:col-span-2'>
											{t('Next run: {{when}}', {
												when: new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short', timeZone: scheduleTimeZone }).format(
													nextRun
												),
											})}
										</p>
									) : null}
								</>
							) : null}
						</div>
					</section>

					<section className='flex flex-col gap-3'>
						<div>
							<h3 className='text-base font-semibold'>{t('Conditions')}</h3>
							<p className='text-sm text-disabled'>{t('Leave empty to always run.')}</p>
						</div>
						<ConditionSetEditor
							value={form.conditions}
							onChange={(value) => set('conditions', value)}
							fieldSuggestions={triggerConfigFields[form.triggerType]}
						/>
					</section>

					<section className='flex flex-col gap-3'>
						<div>
							<h3 className='text-base font-semibold'>{t('Actions')}</h3>
							<p className='text-sm text-disabled'>{t('Actions run in order.')}</p>
						</div>
						<ActionListEditor actions={form.actions} onChange={(actions) => set('actions', actions)} workspaceId={props.workspaceId} />
					</section>

					<section className='border-cardBorder flex flex-col gap-3 rounded-md border p-3'>
						<div className='flex flex-wrap items-center justify-between gap-2'>
							<div>
								<h3 className='text-base font-semibold'>{t('Test run')}</h3>
								<p className='text-sm text-disabled'>{t('Try the draft with sample data. Nothing is executed.')}</p>
							</div>
							<Button type='button' variant='simple' size='small' onClick={runTest} disabled={testing}>
								{t('Run test')}
							</Button>
						</div>

						<div className='flex flex-col gap-2'>
							{sample.map((pair, index) => (
								<div key={index} className='grid grid-cols-1 items-end gap-2 sm:grid-cols-[1fr_1fr_auto]'>
									<Input
										label={t('Field')}
										value={pair.key}
										onChange={(e) => setSample((prev) => prev.map((item, i) => (i === index ? { ...item, key: e.target.value } : item)))}
									/>
									<Input
										label={t('Value')}
										value={pair.value}
										onChange={(e) => setSample((prev) => prev.map((item, i) => (i === index ? { ...item, value: e.target.value } : item)))}
									/>
									<Button
										type='button'
										variant='simple'
										size='small'
										onClick={() => setSample((prev) => prev.filter((_, i) => i !== index))}
										LeftIcon={<TrashIcon className='h-4 w-4' />}
									>
										{t('Remove')}
									</Button>
								</div>
							))}
							<Button
								type='button'
								variant='simple'
								size='small'
								onClick={() => setSample((prev) => [...prev, { key: '', value: '' }])}
								LeftIcon={<PlusIcon className='h-4 w-4' />}
							>
								{t('Add sample field')}
							</Button>
						</div>

						{testResult ? (
							<div className='flex flex-col gap-2 text-sm'>
								<div className={testResult.conditions_matched ? 'text-success' : 'text-danger'}>
									{testResult.conditions_matched ? t('Conditions matched') : t('Conditions did not match')}
								</div>
								{testResult.actions.map((action, index) => (
									<div key={index} className='rounded bg-secondary/10 p-2'>
										<div className='font-medium'>
											{index + 1}. {action.type} {action.note ? <span className='text-disabled'>— {action.note}</span> : null}
										</div>
										{action.config ? (
											<pre className='mt-1 overflow-x-auto text-xs text-disabled'>{JSON.stringify(action.config, null, 2)}</pre>
										) : null}
									</div>
								))}
							</div>
						) : null}
					</section>

					<ModalFooter>
						<Button type='button' variant='simple' size='small' onClick={() => requestClose(false)}>
							{t('Cancel')}
						</Button>
						<Button type='submit' size='small' disabled={creating || updating}>
							{props.workflow ? t('Update') : t('Create')}
						</Button>
					</ModalFooter>
				</form>
			</Modal>

			<Modal open={discardOpen} setOpen={setDiscardOpen} title={t('Discard this workflow?')} className='max-w-md'>
				<div className='p-4'>
					<p>{t('Your unsaved changes will be lost.')}</p>
					<ModalFooter className='mt-6'>
						<Button type='button' variant='simple' size='small' onClick={() => setDiscardOpen(false)}>
							{t('Keep editing')}
						</Button>
						<Button
							type='button'
							variant='danger'
							size='small'
							onClick={() => {
								setDiscardOpen(false);
								props.setOpen(false);
							}}
						>
							{t('Discard')}
						</Button>
					</ModalFooter>
				</div>
			</Modal>
		</>
	);
}

function sampleRows(trigger: WorkflowTriggerType) {
	return Object.entries(samplePayload(trigger)).map(([key, value]) => ({ key, value }));
}

// pairsToPayload turns dotted field paths back into the nested object shape the
// trigger payload has, so "response.name" matches what the engine looks up.
export function pairsToPayload(pairs: Array<{ key: string; value: string }>): Record<string, unknown> {
	const payload: Record<string, unknown> = {};
	for (const pair of pairs) {
		const path = pair.key.trim();
		if (!path) continue;
		let value: unknown = pair.value;
		try {
			value = JSON.parse(pair.value);
		} catch {
			value = pair.value;
		}
		const parts = path.split('.');
		let cursor = payload;
		parts.forEach((part, index) => {
			if (index === parts.length - 1) {
				cursor[part] = value;
				return;
			}
			if (typeof cursor[part] !== 'object' || cursor[part] === null) cursor[part] = {};
			cursor = cursor[part] as Record<string, unknown>;
		});
	}
	return payload;
}
