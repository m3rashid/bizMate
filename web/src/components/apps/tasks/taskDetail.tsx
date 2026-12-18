'use client';

import { getQueryClient } from '@/api/provider';
import { baseUrl } from '@/api/config';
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
import { AssetThumbnail } from '@/components/lib/assetThumbnail';
import { Button } from '@/components/lib/button';
import { Drawer } from '@/components/lib/drawer';
import { EmptyState } from '@/components/lib/emptyState';
import { Input } from '@/components/lib/input';
import { PageLoader } from '@/components/lib/loaders';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { cn } from '@/utils/helpers';
import { TaskDetail } from '@/utils/types';
import { useFormatDateTime } from '@/hooks/dateLocale';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_CREATE, PERMISSION_DELETE, PERMISSION_UPDATE } from '@/utils/constants';
import Link from '@/compat/link';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { TaskPriorityChip, TaskStatusChip } from './taskMeta';

export function TaskDetailDrawer(props: {
	workspaceId: string;
	taskId: string | null;
	setTaskId: (id: string | null) => void;
	onEdit: (task: TaskDetail) => void;
	onCreateSubtask: (parentId: string) => void;
}) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const { hasPermission } = usePermission();
	const canCreate = hasPermission('task', PERMISSION_CREATE);
	const canUpdate = hasPermission('task', PERMISSION_UPDATE);
	const canDelete = hasPermission('task', PERMISSION_DELETE);
	const { data, isPending } = useGetTask(props.workspaceId, props.taskId);
	const task = data?.data;
	const { data: project } = useGetProject(props.workspaceId, task?.project_id || undefined);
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

	const checklistDone = task?.checklist.filter((item) => item.done).length ?? 0;
	const checklistTotal = task?.checklist.length ?? 0;

	return (
		<Drawer
			open={!!props.taskId}
			setOpen={(open) => !open && props.setTaskId(null)}
			from='right'
			title={task?.title || t('Task')}
			className='max-w-2xl'
		>
			{isPending ? (
				<PageLoader />
			) : !task ? (
				<div className='p-6'>
					<EmptyState title={t('Could not load the task')} />
				</div>
			) : (
				<div className='flex flex-col gap-5 p-4 pb-16'>
					<div className='flex flex-wrap items-center gap-2 rounded-lg bg-gray-50 p-2.5 ring-1 ring-gray-100'>
						<TaskStatusChip status={task.status} />
						<TaskPriorityChip priority={task.priority} />
						{task.project_id ? (
							<Link
								href={`/app/${props.workspaceId}/projects/${task.project_id}`}
								className='hover:text-primary rounded-md bg-white px-2 py-0.5 text-xs ring-1 ring-gray-200'
							>
								{project?.data?.name || t('Project')}
							</Link>
						) : null}
						{task.due_date ? <span className='text-disabled text-xs'>{formatDateTime(task.due_date)}</span> : null}
						<div className='ms-auto flex items-center gap-2'>
							{canUpdate ? (
								<Button size='small' variant='simple' onClick={() => props.onEdit(task)}>
									{t('Edit')}
								</Button>
							) : null}
							{canDelete ? (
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
							) : null}
						</div>
					</div>

					{task.description ? <p className='text-sm leading-6 whitespace-pre-wrap'>{task.description}</p> : null}

					<dl className='@vsm:grid-cols-2 grid grid-cols-1 gap-3'>
						<div>
							<dt className='text-disabled mb-1 text-xs font-semibold uppercase'>{t('Assignees')}</dt>
							<dd className='flex flex-wrap gap-1'>
								{task.assignees.length === 0 ? <span className='text-disabled text-sm'>-</span> : null}
								{task.assignees.map((assignee) => (
									<span key={assignee.id} className='bg-pageBg rounded-md px-2 py-1 text-xs'>
										{assignee.name}
									</span>
								))}
							</dd>
						</div>
						<div>
							<dt className='text-disabled mb-1 text-xs font-semibold uppercase'>{t('Labels')}</dt>
							<dd className='flex flex-wrap gap-1'>
								{task.labels.length === 0 ? <span className='text-disabled text-sm'>-</span> : null}
								{task.labels.map((label) => (
									<span key={label.id} className='bg-primaryLight rounded-md px-2 py-1 text-xs'>
										{label.name}
									</span>
								))}
							</dd>
						</div>
					</dl>

					<hr className='border-gray-200' />

					<section>
						<div className='mb-2 flex items-center justify-between'>
							<h3 className='text-sm font-semibold'>{t('Checklist')}</h3>
							{checklistTotal > 0 ? <span className='text-disabled text-xs'>{`${checklistDone}/${checklistTotal}`}</span> : null}
						</div>
						{checklistTotal > 0 ? (
							<div className='bg-skeletonLight mb-2 h-1.5 w-full overflow-hidden rounded-full'>
								<div className='bg-primary h-full rounded-full' style={{ width: `${Math.round((checklistDone / checklistTotal) * 100)}%` }} />
							</div>
						) : null}
						<div className='flex flex-col gap-1'>
							{task.checklist.length === 0 ? <span className='text-disabled text-sm'>{t('No checklist items')}</span> : null}
							{task.checklist.map((item) => (
								<div key={item.id} className='flex items-center gap-2 rounded-md px-1 py-1 hover:bg-gray-50'>
									<input
										type='checkbox'
										checked={item.done}
										aria-label={item.text}
										className='cursor-pointer'
										disabled={!canUpdate}
										onChange={() => updateChecklistItem({ id: item.id, text: item.text, done: !item.done, position: item.position })}
									/>
									<span className={cn('flex-1 text-sm', item.done ? 'text-disabled line-through' : '')}>{item.text}</span>
									{canUpdate ? (
										<AlertDialog
											title={t('Are you sure?')}
											description={t('This action cannot be undone.')}
											confirmAction={() => deleteChecklistItem(item.id)}
										>
											<button
												type='button'
												aria-label={`${t('Delete')} ${item.text}`}
												className='text-disabled hover:bg-dangerLight hover:text-danger rounded-md px-2'
											>
												&times;
											</button>
										</AlertDialog>
									) : null}
								</div>
							))}
						</div>
						{canUpdate ? (
							<form className='mt-2 flex items-end gap-2' onSubmit={submitChecklistItem}>
								<Input
									name='checklist_item'
									value={checklistText}
									onChange={(e) => setChecklistText(e.target.value)}
									placeholder={t('Add checklist item')}
								/>
								<Button type='submit' size='small' variant='simple'>
									{t('Add')}
								</Button>
							</form>
						) : null}
					</section>

					<section>
						<div className='mb-2 flex items-center justify-between'>
							<h3 className='text-sm font-semibold'>{t('Subtasks')}</h3>
							{canCreate ? (
								<Button size='small' variant='simple' onClick={() => props.onCreateSubtask(task.id)}>
									{t('Add subtask')}
								</Button>
							) : null}
						</div>
						<div className='flex flex-col gap-1'>
							{task.subtasks.length === 0 ? <span className='text-disabled text-sm'>{t('No subtasks yet')}</span> : null}
							{task.subtasks.map((subtask) => (
								<button
									key={subtask.id}
									type='button'
									onClick={() => props.setTaskId(subtask.id)}
									className='flex items-center gap-2 rounded-md px-2 py-1.5 text-start text-sm ring-1 ring-gray-100 hover:bg-gray-50'
								>
									<TaskStatusChip status={subtask.status} />
									<span className='flex-1 truncate'>{subtask.title}</span>
								</button>
							))}
						</div>
					</section>

					<section>
						<h3 className='mb-2 text-sm font-semibold'>{t('Comments')}</h3>
						<div className='flex flex-col gap-2'>
							{task.comments.length === 0 ? <span className='text-disabled text-sm'>{t('No comments yet')}</span> : null}
							{task.comments.map((item) => (
								<div key={item.id} className='rounded-lg bg-gray-50 p-3 ring-1 ring-gray-100'>
									<div className='flex items-center justify-between gap-2'>
										<div className='text-xs font-semibold'>{item.user_name}</div>
										<div className='text-disabled flex items-center gap-2 text-xs'>
											{formatDateTime(item.created_at)}
											{canUpdate ? (
												<AlertDialog
													title={t('Are you sure?')}
													description={t('This action cannot be undone.')}
													confirmAction={() => deleteComment(item.id)}
												>
													<button type='button' aria-label={t('Delete comment')} className='hover:text-danger'>
														&times;
													</button>
												</AlertDialog>
											) : null}
										</div>
									</div>
									<p className='mt-1 text-sm whitespace-pre-wrap'>{item.body}</p>
								</div>
							))}
						</div>
						{canUpdate ? (
							<form className='mt-2 flex flex-col gap-2' onSubmit={submitComment}>
								<TextAreaInput
									name='comment'
									rows={2}
									value={comment}
									onChange={(e) => setComment(e.target.value)}
									placeholder={t('Write a comment')}
								/>
								<Button type='submit' size='small' variant='simple' className='self-end'>
									{t('Add comment')}
								</Button>
							</form>
						) : null}
					</section>

					<section>
						<h3 className='mb-2 text-sm font-semibold'>{t('Attachments')}</h3>
						<div className='flex flex-col gap-1'>
							{task.attachments.length === 0 ? <span className='text-disabled text-sm'>{t('No attachments yet')}</span> : null}
							{task.attachments.map((attachment) => (
								<div key={attachment.id} className='flex items-center justify-between gap-2 rounded-md px-1 py-1 text-sm hover:bg-gray-50'>
									<AssetThumbnail
										src={`${baseUrl}/${props.workspaceId}/tasks/${task.id}/attachments/${attachment.id}/thumbnail`}
										name={attachment.name}
										contentType={attachment.content_type}
									/>
									<button
										type='button'
										className='text-primary min-w-0 flex-1 truncate text-start hover:underline'
										onClick={() => downloadTaskAttachment(props.workspaceId, task.id, attachment.id)}
									>
										{attachment.name}
									</button>
									{canUpdate ? (
										<AlertDialog
											title={t('Are you sure?')}
											description={t('This action cannot be undone.')}
											confirmAction={() => deleteAttachment(attachment.id)}
										>
											<button
												type='button'
												aria-label={`${t('Delete')} ${attachment.name}`}
												className='text-disabled hover:bg-dangerLight hover:text-danger rounded-md px-2'
											>
												&times;
											</button>
										</AlertDialog>
									) : null}
								</div>
							))}
						</div>
						{canUpdate ? (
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
						) : null}
					</section>
				</div>
			)}
		</Drawer>
	);
}
