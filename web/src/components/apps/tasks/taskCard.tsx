'use client';

import { useDeleteTaskMutation } from '@/api/tasks/client';
import { CardActions } from '@/components/lib/cardActions';
import { Task } from '@/utils/types';
import { useFormatDateTime } from '@/hooks/dateLocale';
import PencilSquareIcon from '@heroicons/react/24/outline/PencilSquareIcon';
import TrashIcon from '@heroicons/react/24/outline/TrashIcon';
import { useTranslation } from 'react-i18next';
import { TaskPriorityChip, TaskStatusChip } from './taskMeta';

export function TaskCard(
	props: Task & {
		workspaceId: string;
		onOpen: () => void;
		onEdit: () => void;
		// selection (and the bulk action bar) is only wired on the dedicated
		// Tasks page; project detail reuses the same card without it
		selectable?: boolean;
		selected?: boolean;
		onSelect?: () => void;
		projectName?: string;
	}
) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const { mutate: deleteTask } = useDeleteTaskMutation(props.workspaceId);

	return (
		<div className='relative h-min select-none rounded-lg p-2.5 shadow-lg ring-2 ring-gray-100 hover:ring-primary'>
			<CardActions
				actions={[
					{ label: t('Edit task'), icon: <PencilSquareIcon className='h-8 w-8 p-1.5' />, onClick: props.onEdit },
					{
						label: t('Delete task'),
						icon: <TrashIcon className='h-8 w-8 p-1.5' />,
						danger: true,
						onClick: () => deleteTask(props.id),
						confirm: { title: t('Are you sure?'), description: t('Are you sure you want to delete this task?') },
					},
				]}
			/>
			<button type='button' onClick={props.onOpen} className='w-full text-left'>
				<div className='flex flex-wrap items-center gap-1.5'>
					{props.selectable ? (
						<input
							type='checkbox'
							aria-label={props.title}
							checked={!!props.selected}
							onChange={props.onSelect}
							onClick={(e) => e.stopPropagation()}
						/>
					) : null}
					<TaskStatusChip status={props.status} />
					<TaskPriorityChip priority={props.priority} />
				</div>
				<h3 className='mt-2 font-semibold'>{props.title}</h3>
				{props.description ? <p className='mt-1 line-clamp-2 text-sm text-disabled'>{props.description}</p> : null}

				{props.due_date ? <div className='mt-2 text-xs text-disabled'>{formatDateTime(props.due_date)}</div> : null}

				<div className='mt-2 flex flex-wrap gap-1'>
					{props.projectName ? <span className='rounded-md bg-pageBg px-2 py-0.5 text-xs font-medium'>{props.projectName}</span> : null}
					{(props.assignees || []).map((assignee) => (
						<span key={assignee.id} className='rounded-md bg-pageBg px-2 py-0.5 text-xs'>
							{assignee.name}
						</span>
					))}
					{(props.labels || []).map((label) => (
						<span key={label.id} className='rounded-md bg-primaryLight px-2 py-0.5 text-xs'>
							{label.name}
						</span>
					))}
				</div>
			</button>
		</div>
	);
}
