'use client';

import { useUpdateTaskStatusMutation } from '@/api/tasks/client';
import { TaskCard } from '@/components/apps/tasks/taskCard';
import { TaskStatusChip } from '@/components/apps/tasks/taskMeta';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { cn } from '@/utils/helpers';
import { Task, TaskStatus } from '@/utils/types';
import {
	DndContext,
	DragEndEvent,
	DragOverlay,
	KeyboardSensor,
	PointerSensor,
	closestCorners,
	useDraggable,
	useDroppable,
	useSensor,
	useSensors,
} from '@dnd-kit/core';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { taskStatusValues } from './taskMeta';

function BoardCard(props: { task: Task; workspaceId: string; projectName?: string; onOpen: () => void }) {
	const { attributes, listeners, setNodeRef, isDragging } = useDraggable({ id: props.task.id });

	return (
		<div
			ref={setNodeRef}
			{...listeners}
			{...attributes}
			className={cn('cursor-grab touch-none rounded-lg transition-opacity active:cursor-grabbing', isDragging ? 'opacity-40' : '')}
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
			data-testid={`board-column-${props.status}`}
			className={cn(
				'flex min-h-64 flex-col rounded-xl border border-gray-200 bg-gray-50 transition-colors',
				isOver ? 'border-primary/50 bg-primaryLight/40' : ''
			)}
		>
			<div className='flex items-center justify-between gap-2 border-b border-gray-200 px-3 py-2'>
				<TaskStatusChip status={props.status} />
				<span className='text-disabled rounded-full bg-white px-2 text-xs font-medium ring-1 ring-gray-200'>{props.tasks.length}</span>
			</div>
			<div className='flex max-h-[70vh] flex-1 flex-col gap-2 overflow-y-auto p-2'>
				{props.tasks.length === 0 ? (
					<div className='text-disabled flex flex-1 items-center justify-center rounded-lg border border-dashed border-gray-300 px-2 py-6 text-xs'>
						{t('Drop tasks here')}
					</div>
				) : null}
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
		</div>
	);
}

export function TaskBoard(props: { workspaceId: string; tasks: Task[]; onOpenTask: (taskId: string) => void; projectNameById: Map<string, string> }) {
	const { mutate: updateStatus } = useUpdateTaskStatusMutation(props.workspaceId);
	const { hasPermission } = usePermission();
	const canUpdate = hasPermission('task', PERMISSION_UPDATE);
	const [activeTaskId, setActiveTaskId] = useState<string | null>(null);
	const sensors = useSensors(useSensor(PointerSensor, { activationConstraint: { distance: 5 } }), useSensor(KeyboardSensor));
	const activeTask = props.tasks.find((task) => task.id === activeTaskId);

	function handleDragEnd(event: DragEndEvent) {
		setActiveTaskId(null);
		const taskId = String(event.active.id);
		const status = event.over?.id as TaskStatus | undefined;
		const task = props.tasks.find((item) => item.id === taskId);
		if (!status || !task || task.status === status) return;
		updateStatus({ id: taskId, status });
	}

	const board = (
		<div className='@vmd:grid-cols-2 @vlg:grid-cols-4 grid grid-cols-1 gap-4'>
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
	);

	// read-only roles still see the board, they just cannot drag cards between columns
	if (!canUpdate) return board;

	return (
		<DndContext
			sensors={sensors}
			collisionDetection={closestCorners}
			onDragStart={(event) => setActiveTaskId(String(event.active.id))}
			onDragEnd={handleDragEnd}
			onDragCancel={() => setActiveTaskId(null)}
		>
			{board}
			<DragOverlay>
				{activeTask ? (
					<div className='cursor-grabbing rounded-lg shadow-xl'>
						<TaskCard
							{...activeTask}
							workspaceId={props.workspaceId}
							projectName={activeTask.project_id ? props.projectNameById.get(activeTask.project_id) : undefined}
							compact
							onOpen={() => props.onOpenTask(activeTask.id)}
						/>
					</div>
				) : null}
			</DragOverlay>
		</DndContext>
	);
}
