'use client';

import { useUpdateTaskStatusMutation } from '@/api/tasks/client';
import { TaskCard } from '@/components/apps/tasks/taskCard';
import { TaskStatusChip } from '@/components/apps/tasks/taskMeta';
import { cn } from '@/utils/helpers';
import { Task, TaskStatus } from '@/utils/types';
import {
	DndContext,
	DragEndEvent,
	KeyboardSensor,
	PointerSensor,
	closestCorners,
	useDraggable,
	useDroppable,
	useSensor,
	useSensors,
} from '@dnd-kit/core';
import { CSS } from '@dnd-kit/utilities';
import { useTranslation } from 'react-i18next';
import { taskStatusValues } from './taskMeta';

function BoardCard(props: { task: Task; workspaceId: string; projectName?: string; onOpen: () => void }) {
	const { attributes, listeners, setNodeRef, transform, isDragging } = useDraggable({ id: props.task.id });

	return (
		<div
			ref={setNodeRef}
			{...listeners}
			{...attributes}
			style={{ transform: CSS.Translate.toString(transform) }}
			className={cn('cursor-grab', isDragging ? 'opacity-60' : '')}
		>
			<TaskCard {...props.task} workspaceId={props.workspaceId} projectName={props.projectName} compact onOpen={props.onOpen} />
		</div>
	);
}

function BoardColumn(props: {
	status: TaskStatus;
	tasks: Task[];
	workspaceId: string;
	projectNameById: Map<string, string>;
	onOpenTask: (taskId: string) => void;
}) {
	const { t } = useTranslation();
	const { setNodeRef, isOver } = useDroppable({ id: props.status });

	return (
		<div
			ref={setNodeRef}
			className={cn('flex min-h-64 flex-col gap-2 rounded-lg bg-gray-50 p-2 ring-1 ring-gray-200', isOver ? 'ring-2 ring-primary' : '')}
		>
			<div className='flex items-center justify-between px-1'>
				<TaskStatusChip status={props.status} />
				<span className='rounded-full bg-white px-2 text-xs font-medium text-disabled ring-1 ring-gray-200'>{props.tasks.length}</span>
			</div>
			{props.tasks.length === 0 ? <div className='px-1 py-2 text-xs text-disabled'>{t('Drop tasks here')}</div> : null}
			{props.tasks.map((task) => (
				<BoardCard
					key={task.id}
					task={task}
					workspaceId={props.workspaceId}
					projectName={task.project_id ? props.projectNameById.get(task.project_id) : undefined}
					onOpen={() => props.onOpenTask(task.id)}
				/>
			))}
		</div>
	);
}

export function TaskBoard(props: { workspaceId: string; tasks: Task[]; onOpenTask: (taskId: string) => void; projectNameById: Map<string, string> }) {
	const { mutate: updateStatus } = useUpdateTaskStatusMutation(props.workspaceId);
	const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 5 } }), useSensor(KeyboardSensor));

	function handleDragEnd(event: DragEndEvent) {
		const taskId = String(event.active.id);
		const status = event.over?.id as TaskStatus | undefined;
		const task = props.tasks.find((item) => item.id === taskId);
		if (!status || !task || task.status === status) return;
		updateStatus({ id: taskId, status });
	}

	return (
		<DndContext sensors={sensors} collisionDetection={closestCorners} onDragEnd={handleDragEnd}>
			<div className='grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-4'>
				{taskStatusValues.map((status) => (
					<BoardColumn
						key={status}
						status={status}
						workspaceId={props.workspaceId}
						tasks={props.tasks.filter((task) => task.status === status)}
						projectNameById={props.projectNameById}
						onOpenTask={props.onOpenTask}
					/>
				))}
			</div>
		</DndContext>
	);
}
