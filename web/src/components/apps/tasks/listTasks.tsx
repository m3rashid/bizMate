'use client';

import { queryKeys } from '@/api/queryKeys';
import { useCreateTaskLabelMutation, useDeleteTaskLabelMutation, useGetTaskLabels } from '@/api/tasks/client';
import { TaskFormModal } from '@/components/apps/tasks/taskForm';
import { TaskDetailDrawer } from '@/components/apps/tasks/taskDetail';
import { TaskCard } from '@/components/apps/tasks/taskCard';
import { Button } from '@/components/lib/button';
import { CardList } from '@/components/lib/cardList';
import { Input } from '@/components/lib/input';
import { Modal } from '@/components/lib/modal';
import { Task, TaskDetail } from '@/utils/types';
import { FormEvent, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

function LabelsModal(props: { open: boolean; setOpen: (open: boolean) => void; workspaceId: string }) {
	const { t } = useTranslation();
	const { data } = useGetTaskLabels(props.workspaceId);
	const { mutate: createLabel } = useCreateTaskLabelMutation(props.workspaceId);
	const { mutate: deleteLabel } = useDeleteTaskLabelMutation(props.workspaceId);
	const [name, setName] = useState('');

	function submit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const trimmed = name.trim();
		if (!trimmed) return;
		createLabel({ name: trimmed }, { onSuccess: () => setName('') });
	}

	return (
		<Modal open={props.open} setOpen={props.setOpen} title={t('Labels')}>
			<div className='p-4'>
				<div className='flex flex-col gap-1'>
					{(data?.data || []).length === 0 ? <span className='text-sm text-disabled'>{t('No labels yet')}</span> : null}
					{(data?.data || []).map((label) => (
						<div key={label.id} className='flex items-center justify-between rounded-md bg-pageBg px-2 py-1 text-sm'>
							<span>{label.name}</span>
							<button
								type='button'
								aria-label={`${t('Delete')} ${label.name}`}
								className='rounded-md px-2 text-disabled hover:bg-dangerLight hover:text-danger'
								onClick={() => deleteLabel(label.id)}
							>
								&times;
							</button>
						</div>
					))}
				</div>

				<form className='mt-3 flex items-end gap-2' onSubmit={submit}>
					<Input name='label_name' label={t('Label name')} value={name} onChange={(e) => setName(e.target.value)} />
					<Button type='submit' size='small' variant='simple'>
						{t('Add')}
					</Button>
				</form>
			</div>
		</Modal>
	);
}

export function ListTasks(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const [formOpen, setFormOpen] = useState(false);
	const [formTask, setFormTask] = useState<TaskDetail | Task | null>(null);
	const [parentId, setParentId] = useState<string | null>(null);
	const [detailTaskId, setDetailTaskId] = useState<string | null>(null);
	const [labelsOpen, setLabelsOpen] = useState(false);
	const [projectFilter, setProjectFilter] = useState('');

	// deep links open the task / filter the list after hydration
	useEffect(() => {
		const params = new URLSearchParams(window.location.search);
		const taskParam = params.get('task');
		if (taskParam) setDetailTaskId(taskParam);
		setProjectFilter(params.get('project') || '');
	}, []);

	function openCreate(parent?: string) {
		setFormTask(null);
		setParentId(parent || null);
		setFormOpen(true);
	}

	function openEdit(task: TaskDetail | Task) {
		setFormTask(task);
		setParentId(null);
		setFormOpen(true);
	}

	return (
		<>
			<TaskFormModal open={formOpen} setOpen={setFormOpen} workspaceId={props.workspaceId} task={formTask} parentId={parentId} />
			<TaskDetailDrawer
				workspaceId={props.workspaceId}
				taskId={detailTaskId}
				setTaskId={setDetailTaskId}
				onEdit={openEdit}
				onCreateSubtask={(parent) => openCreate(parent)}
			/>
			<LabelsModal open={labelsOpen} setOpen={setLabelsOpen} workspaceId={props.workspaceId} />

			<CardList<Task>
				title={t('Tasks')}
				description={t('Plan, track and finish the work of your team')}
				paginateUrl={`/${props.workspaceId}/tasks/all${projectFilter ? `?project_id=${projectFilter}` : ''}`}
				queryKeys={[queryKeys.tasks, projectFilter]}
				workspaceId={props.workspaceId}
				defaultEmptyStateName='tasks'
				otherActions={
					<div className='flex items-center gap-2'>
						<Button size='small' variant='simple' onClick={() => setLabelsOpen(true)}>
							{t('Labels')}
						</Button>
						<Button size='small' onClick={() => openCreate()}>
							{t('New task')}
						</Button>
					</div>
				}
				cardRenderer={(task) => (
					<TaskCard {...task} workspaceId={props.workspaceId} onOpen={() => setDetailTaskId(task.id)} onEdit={() => openEdit(task)} />
				)}
			/>
		</>
	);
}
