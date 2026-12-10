'use client';

import { getQueryClient } from '@/api/provider';
import { queryKeys } from '@/api/queryKeys';
import { useGetProject } from '@/api/projects/client';
import {
	downloadTaskAttachment,
	useAddChecklistItemMutation,
	useAddTaskCommentMutation,
	useDeleteChecklistItemMutation,
	useDeleteTaskAttachmentMutation,
	useDeleteTaskCommentMutation,
	useDeleteTaskMutation,
	useGetTask,
	useUpdateChecklistItemMutation,
	uploadTaskAttachment,
} from '@/api/tasks/client';
import { AlertDialog } from '@/components/lib/alertDialog';
import { Button } from '@/components/lib/button';
import { Drawer } from '@/components/lib/drawer';
import { Input } from '@/components/lib/input';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { cn } from '@/utils/helpers';
import { TaskDetail } from '@/utils/types';
import { format } from 'date-fns';
import Link from 'next/link';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { TaskPriorityChip, TaskStatusChip } from './taskMeta';

function formatDueDate(value: string): string {
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) return value;
	return format(date, 'dd MMM yyyy, hh:mm aa');
}

export function TaskDetailDrawer(props: {
	workspaceId: string;
	taskId: string | null;
	setTaskId: (id: string | null) => void;
	onEdit: (task: TaskDetail) => void;
	onCreateSubtask: (parentId: string) => void;
}) {
	const { t } = useTranslation();
	const { data, isPending } = useGetTask(props.workspaceId, props.taskId);
	const task = data?.data;
	const { data: project } = useGetProject(props.workspaceId, task?.project_id);
	const [comment, setComment] = useState('');
	const [checklistText, setChecklistText] = useState('');
	const [uploading, setUploading] = useState(false);

	const { mutate: deleteTask } = useDeleteTaskMutation(props.workspaceId);
	const { mutate: addComment } = useAddTaskCommentMutation(props.workspaceId, props.taskId || '');
	const { mutate: deleteComment } = useDeleteTaskCommentMutation(props.workspaceId, props.taskId || '');
	const { mutate: addChecklistItem } = useAddChecklistItemMutation(props.workspaceId, props.taskId || '');
	const { mutate: updateChecklistItem } = useUpdateChecklistItemMutation(props.workspaceId, props.taskId || '');
	const { mutate: deleteChecklistItem } = useDeleteChecklistItemMutation(props.workspaceId, props.taskId || '');
	const { mutate: deleteAttachment } = useDeleteTaskAttachmentMutation(props.workspaceId, props.taskId || '');

	function submitComment(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const body = comment.trim();
		if (!body) return;
		addComment(body, { onSuccess: () => setComment('') });
	}

	function submitChecklistItem(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const text = checklistText.trim();
		if (!text || !task) return;
		addChecklistItem({ text, position: task.checklist.length }, { onSuccess: () => setChecklistText('') });
	}

	async function uploadFile(file: File | undefined) {
		if (!file || !task) return;
		setUploading(true);
		try {
			await uploadTaskAttachment(props.workspaceId, task.id, file);
			await getQueryClient().invalidateQueries({ queryKey: [queryKeys.task, props.workspaceId, task.id] });
			toast.success(t('File uploaded successfully'));
		} catch {
			toast.error(t('File upload failed'));
		} finally {
			setUploading(false);
		}
	}

	return (
		<Drawer open={!!props.taskId} setOpen={(open) => !open && props.setTaskId(null)} from='right' title={task?.title || t('Task')} className='max-w-2xl'>
			{isPending || !task ? (
				<div className='p-6 text-sm text-disabled'>{t('Loading')}...</div>
			) : (
				<div className='flex flex-col gap-6 p-4 pb-16'>
					<div className='flex flex-wrap items-center gap-2'>
						<TaskStatusChip status={task.status} />
						<TaskPriorityChip priority={task.priority} />
						{task.project_id ? (
							<Link href={`/app/${props.workspaceId}/projects/${task.project_id}`} className='rounded-md bg-pageBg px-2 py-0.5 text-xs hover:text-primary'>
								{project?.data?.name || t('Project')}
							</Link>
						) : null}
						{task.due_date ? <span className='text-xs text-disabled'>{formatDueDate(task.due_date)}</span> : null}
						<div className='ml-auto flex items-center gap-2'>
							<Button size='small' variant='simple' onClick={() => props.onEdit(task)}>
								{t('Edit')}
							</Button>
							<AlertDialog
								title={t('Are you sure?')}
								description={t('Are you sure you want to delete this task?')}
								confirmAction={() => {
									deleteTask(task.id);
									props.setTaskId(null);
								}}
							>
								<Button size='small' variant='danger'>
									{t('Delete')}
								</Button>
							</AlertDialog>
						</div>
					</div>

					{task.description ? <p className='whitespace-pre-wrap text-sm'>{task.description}</p> : null}

					<div className='flex flex-wrap gap-4 text-sm'>
						<div>
							<div className='mb-1 text-xs font-semibold uppercase text-disabled'>{t('Assignees')}</div>
							<div className='flex flex-wrap gap-1'>
								{task.assignees.length === 0 ? <span className='text-disabled'>-</span> : null}
								{task.assignees.map((assignee) => (
									<span key={assignee.id} className='rounded-md bg-pageBg px-2 py-1 text-xs'>
										{assignee.name}
									</span>
								))}
							</div>
						</div>
						<div>
							<div className='mb-1 text-xs font-semibold uppercase text-disabled'>{t('Labels')}</div>
							<div className='flex flex-wrap gap-1'>
								{task.labels.length === 0 ? <span className='text-disabled'>-</span> : null}
								{task.labels.map((label) => (
									<span key={label.id} className='rounded-md bg-pageBg px-2 py-1 text-xs'>
										{label.name}
									</span>
								))}
							</div>
						</div>
					</div>

					<section>
						<h3 className='mb-2 text-sm font-semibold'>{t('Checklist')}</h3>
						<div className='flex flex-col gap-1'>
							{task.checklist.map((item) => (
								<div key={item.id} className='flex items-center gap-2'>
									<input
										type='checkbox'
										checked={item.done}
										aria-label={item.text}
										onChange={() => updateChecklistItem({ id: item.id, text: item.text, done: !item.done, position: item.position })}
									/>
									<span className={cn('flex-1 text-sm', item.done ? 'text-disabled line-through' : '')}>{item.text}</span>
									<AlertDialog
										title={t('Are you sure?')}
										description={t('This action cannot be undone.')}
										confirmAction={() => deleteChecklistItem(item.id)}
									>
										<button
											type='button'
											aria-label={`${t('Delete')} ${item.text}`}
											className='rounded-md px-2 text-disabled hover:bg-dangerLight hover:text-danger'
										>
											&times;
										</button>
									</AlertDialog>
								</div>
							))}
						</div>
						<form className='mt-2 flex items-center gap-2' onSubmit={submitChecklistItem}>
							<Input name='checklist_item' value={checklistText} onChange={(e) => setChecklistText(e.target.value)} placeholder={t('Add checklist item')} />
							<Button type='submit' size='small' variant='simple'>
								{t('Add')}
							</Button>
						</form>
					</section>

					<section>
						<div className='mb-2 flex items-center justify-between'>
							<h3 className='text-sm font-semibold'>{t('Subtasks')}</h3>
							<Button size='small' variant='simple' onClick={() => props.onCreateSubtask(task.id)}>
								{t('Add subtask')}
							</Button>
						</div>
						<div className='flex flex-col gap-1'>
							{task.subtasks.length === 0 ? <span className='text-sm text-disabled'>-</span> : null}
							{task.subtasks.map((subtask) => (
								<button
									key={subtask.id}
									type='button'
									onClick={() => props.setTaskId(subtask.id)}
									className='flex items-center gap-2 rounded-md px-2 py-1 text-left text-sm hover:bg-pageBg'
								>
									<TaskStatusChip status={subtask.status} />
									<span className='flex-1'>{subtask.title}</span>
								</button>
							))}
						</div>
					</section>

					<section>
						<h3 className='mb-2 text-sm font-semibold'>{t('Comments')}</h3>
						<div className='flex flex-col gap-2'>
							{task.comments.map((item) => (
								<div key={item.id} className='rounded-md bg-pageBg p-2'>
									<div className='flex items-center justify-between'>
										<div className='text-xs font-semibold'>{item.user_name}</div>
										<div className='flex items-center gap-2 text-xs text-disabled'>
											{format(new Date(item.created_at), 'dd MMM yyyy, hh:mm aa')}
											<AlertDialog
												title={t('Are you sure?')}
												description={t('This action cannot be undone.')}
												confirmAction={() => deleteComment(item.id)}
											>
												<button type='button' aria-label={t('Delete comment')} className='hover:text-danger'>
													&times;
												</button>
											</AlertDialog>
										</div>
									</div>
									<p className='mt-1 whitespace-pre-wrap text-sm'>{item.body}</p>
								</div>
							))}
						</div>
						<form className='mt-2 flex flex-col gap-2' onSubmit={submitComment}>
							<TextAreaInput name='comment' rows={2} value={comment} onChange={(e) => setComment(e.target.value)} placeholder={t('Write a comment')} />
							<Button type='submit' size='small' variant='simple' className='self-end'>
								{t('Add comment')}
							</Button>
						</form>
					</section>

					<section>
						<h3 className='mb-2 text-sm font-semibold'>{t('Attachments')}</h3>
						<div className='flex flex-col gap-1'>
							{task.attachments.map((attachment) => (
								<div key={attachment.id} className='flex items-center justify-between gap-2 text-sm'>
									<button
										type='button'
										className='truncate text-left underline hover:text-primary'
										onClick={() => downloadTaskAttachment(props.workspaceId, task.id, attachment.id, attachment.name)}
									>
										{attachment.name}
									</button>
									<AlertDialog
										title={t('Are you sure?')}
										description={t('This action cannot be undone.')}
										confirmAction={() => deleteAttachment(attachment.id)}
									>
										<button
											type='button'
											aria-label={`${t('Delete')} ${attachment.name}`}
											className='rounded-md px-2 text-disabled hover:bg-dangerLight hover:text-danger'
										>
											&times;
										</button>
									</AlertDialog>
								</div>
							))}
						</div>
						<label className='mt-2 inline-flex cursor-pointer items-center rounded-md border border-gray-300 px-3 py-1.5 text-sm hover:bg-gray-50'>
							{uploading ? t('Uploading') + '...' : t('Upload file')}
							<input
								type='file'
								className='hidden'
								disabled={uploading}
								onChange={(e) => {
									uploadFile(e.target.files?.[0]);
									e.target.value = '';
								}}
							/>
						</label>
					</section>
				</div>
			)}
		</Drawer>
	);
}
