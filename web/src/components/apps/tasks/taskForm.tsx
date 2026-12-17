'use client';

import { useGetProjects } from '@/api/projects/client';
import { useCreateTaskMutation, useGetTaskLabels, useGetTaskMembers, useUpdateTaskMutation } from '@/api/tasks/client';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { Modal } from '@/components/lib/modal';
import { ModalFooter } from '@/components/lib/modalFooter';
import { MultiSelectInput } from '@/components/lib/multiSelectInput';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { Task, TaskDetail } from '@/utils/types';
import { FormEvent, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { useTaskPriorityOptions, useTaskStatusOptions } from './taskMeta';

// datetime-local shows local time; the stored instant is UTC
function toLocalDateTime(iso?: string | null): string {
	if (!iso) return '';
	const date = new Date(iso);
	if (Number.isNaN(date.getTime())) return '';
	return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}

type TaskFormState = {
	title: string;
	description: string;
	status: string;
	priority: string;
	dueDate: string;
	projectId: string;
	assignees: string[];
	labelIds: string[];
};

const emptyForm: TaskFormState = {
	title: '',
	description: '',
	status: 'todo',
	priority: '0',
	dueDate: '',
	projectId: '',
	assignees: [],
	labelIds: [],
};

export function TaskFormModal(props: {
	open: boolean;
	setOpen: (open: boolean) => void;
	workspaceId: string;
	task?: TaskDetail | Task | null;
	parentId?: string | null;
	defaultProjectId?: string | null;
	onSaved?: (task: TaskDetail) => void;
}) {
	const { t } = useTranslation();
	const [form, setForm] = useState<TaskFormState>(emptyForm);
	const statusOptions = useTaskStatusOptions();
	const priorityOptions = useTaskPriorityOptions();
	const { data: labels } = useGetTaskLabels(props.workspaceId);
	const { data: members } = useGetTaskMembers(props.workspaceId);
	const { data: projects } = useGetProjects(props.workspaceId, { limit: 100 });

	useEffect(() => {
		if (!props.open) return;
		const task = props.task;
		setForm({
			title: task?.title || '',
			description: task?.description || '',
			status: task?.status || 'todo',
			priority: String(task?.priority ?? 0),
			dueDate: toLocalDateTime(task?.due_date),
			projectId: task?.project_id || props.defaultProjectId || '',
			assignees: (task?.assignees || []).map((assignee) => assignee.id),
			labelIds: (task?.labels || []).map((label) => label.id),
		});
	}, [props.open, props.task, props.defaultProjectId]);

	const { mutate: createTask, isPending: creating } = useCreateTaskMutation(props.workspaceId, {
		onSuccess: (task) => {
			props.setOpen(false);
			props.onSaved?.(task);
		},
	});
	const { mutate: updateTask, isPending: updating } = useUpdateTaskMutation(props.workspaceId, {
		onSuccess: (task) => {
			props.setOpen(false);
			props.onSaved?.(task);
		},
	});

	function set<K extends keyof TaskFormState>(key: K, value: TaskFormState[K]) {
		setForm((prev) => ({ ...prev, [key]: value }));
	}

	function handleSubmit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const title = form.title.trim();
		if (!title) {
			toast.error(t('Task title is required'));
			return;
		}
		const body = {
			title,
			description: form.description,
			status: form.status,
			priority: Number(form.priority),
			due_date: form.dueDate ? new Date(form.dueDate).toISOString() : null,
			project_id: form.projectId || null,
			assignees: form.assignees,
			label_ids: form.labelIds,
		};
		if (props.task) updateTask({ ...body, id: props.task.id });
		else createTask({ ...body, parent_id: props.parentId || undefined });
	}

	return (
		<Modal open={props.open} setOpen={props.setOpen} title={props.task ? t('Edit task') : t('New task')}>
			<form className='flex h-full max-h-[75vh] flex-col gap-4 overflow-y-auto p-4' onSubmit={handleSubmit}>
				<Input name='title' label={t('Title')} required value={form.title} onChange={(e) => set('title', e.target.value)} />
				<TextAreaInput
					name='description'
					label={t('Description')}
					rows={3}
					value={form.description}
					onChange={(e) => set('description', e.target.value)}
				/>

				<div className='@vsm:grid-cols-2 grid grid-cols-1 gap-4'>
					<SingleSelectInput
						label={t('Status')}
						name='status'
						value={form.status}
						options={statusOptions}
						onChange={(value) => set('status', value)}
					/>
					<SingleSelectInput
						label={t('Priority')}
						name='priority'
						value={form.priority}
						options={priorityOptions}
						onChange={(value) => set('priority', value)}
					/>
				</div>

				<div className='@vsm:grid-cols-2 grid grid-cols-1 gap-4'>
					<Input name='due_date' type='datetime-local' label={t('Due date')} value={form.dueDate} onChange={(e) => set('dueDate', e.target.value)} />
					<SingleSelectInput
						label={t('Project')}
						name='project_id'
						value={form.projectId}
						options={[
							{ value: '', label: t('No project') },
							...(projects?.data.docs || []).map((project) => ({ value: project.id, label: project.name })),
						]}
						onChange={(value) => set('projectId', value)}
					/>
				</div>

				<MultiSelectInput
					name='assignees'
					label={t('Assignees')}
					options={(members?.data || []).map((member) => ({ value: member.id, label: member.name }))}
					value={form.assignees}
					onChange={(value) => set('assignees', value)}
				/>

				<MultiSelectInput
					name='labels'
					label={t('Labels')}
					options={(labels?.data || []).map((label) => ({ value: label.id, label: label.name }))}
					value={form.labelIds}
					onChange={(value) => set('labelIds', value)}
				/>

				<ModalFooter>
					<Button type='button' variant='simple' size='small' onClick={() => props.setOpen(false)}>
						{t('Cancel')}
					</Button>
					<Button type='submit' size='small' disabled={creating || updating}>
						{props.task ? t('Update') : t('Create')}
					</Button>
				</ModalFooter>
			</form>
		</Modal>
	);
}
