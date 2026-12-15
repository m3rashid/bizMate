'use client';

import { useDeleteTaskMutation } from '@/api/tasks/client';
import { CardActions } from '@/components/lib/cardActions';
import { useFormatDateTime } from '@/hooks/dateLocale';
import { cn } from '@/utils/helpers';
import { Task } from '@/utils/types';
import PencilSquareIcon from '@heroicons/react/24/outline/PencilSquareIcon';
import TrashIcon from '@heroicons/react/24/outline/TrashIcon';
import { useTranslation } from 'react-i18next';
import { TaskPriorityChip, TaskStatusChip } from './taskMeta';

export function TaskCard(
	props: Task & {
		workspaceId: string;
		onOpen: () => void;
		onEdit?: () => void;
		canDelete?: boolean;
		// selection (and the bulk action bar) is only wired on the dedicated
		// Tasks page; project detail reuses the same card without it
		selectable?: boolean;
		selected?: boolean;
		onSelect?: () => void;
		projectName?: string;
		// compact drops the description and actions for the board columns
		compact?: boolean;
	}
) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const { mutate: deleteTask } = useDeleteTaskMutation(props.workspaceId);
	const assignees = props.assignees || [];
	const labels = props.labels || [];
	const cardActions = [
		...(props.onEdit ? [{ label: t('Edit task'), icon: <PencilSquareIcon className='h-8 w-8 p-1.5' />, onClick: props.onEdit }] : []),
		...(props.canDelete
			? [
					{
						label: t('Delete task'),
						icon: <TrashIcon className='h-8 w-8 p-1.5' />,
						danger: true,
						onClick: () => deleteTask(props.id),
						confirm: { title: t('Are you sure?'), description: t('Are you sure you want to delete this task?') },
					},
				]
			: []),
	];

	return (
		<div className={cn('relative h-min select-none rounded-lg p-2.5 shadow-xs ring-1 ring-gray-100 hover:ring-primary', props.compact ? 'p-2' : '')}>
			{cardActions.length > 0 ? <CardActions actions={cardActions} /> : null}

			<div className={cn('flex flex-wrap items-center gap-1.5', cardActions.length > 0 ? 'pe-14' : '')}>
				{props.selectable ? <input type='checkbox' aria-label={props.title} checked={!!props.selected} onChange={() => props.onSelect?.()} /> : null}
				<TaskStatusChip status={props.status} />
				<TaskPriorityChip priority={props.priority} />
				{props.subtask_count ? <span className='text-disabled text-xs'>{`${props.subtask_count} ${t('Subtasks')}`}</span> : null}
			</div>

			<button type='button' onClick={props.onOpen} className='mt-2 block w-full text-start'>
				<h3 className='font-semibold'>{props.title}</h3>
				{!props.compact && props.description ? <p className='text-disabled mt-1 line-clamp-2 text-sm'>{props.description}</p> : null}
				{props.due_date ? <div className='text-disabled mt-2 text-xs'>{formatDateTime(props.due_date)}</div> : null}

				<div className='mt-2 flex flex-wrap gap-1'>
					{props.projectName ? <span className='bg-pageBg rounded-md px-2 py-0.5 text-xs font-medium'>{props.projectName}</span> : null}
					{assignees.map((assignee) => (
						<span key={assignee.id} className='bg-pageBg rounded-md px-2 py-0.5 text-xs'>
							{assignee.name}
						</span>
					))}
					{labels.map((label) => (
						<span key={label.id} className='bg-primaryLight rounded-md px-2 py-0.5 text-xs'>
							{label.name}
						</span>
					))}
				</div>
			</button>
		</div>
	);
}
