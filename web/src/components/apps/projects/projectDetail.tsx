'use client';

import { useGetProject } from '@/api/projects/client';
import { useGetTasks } from '@/api/tasks/client';
import { projectStatusVariants } from '@/components/apps/projects/projectCard';
import { ProjectFormModal } from '@/components/apps/projects/projectForm';
import { TaskCard } from '@/components/apps/tasks/taskCard';
import { TaskDetailDrawer } from '@/components/apps/tasks/taskDetail';
import { TaskFormModal } from '@/components/apps/tasks/taskForm';
import { Button } from '@/components/lib/button';
import { Chip } from '@/components/lib/chip';
import { Pagination } from '@/components/lib/pagination';
import { Task, TaskDetail } from '@/utils/types';
import { useFormatDateTime } from '@/hooks/dateLocale';
import Link from 'next/link';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

export function ProjectDetailView(props: { workspaceId: string; projectId: string }) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const [editOpen, setEditOpen] = useState(false);
	const [formOpen, setFormOpen] = useState(false);
	const [formTask, setFormTask] = useState<TaskDetail | Task | null>(null);
	const [parentId, setParentId] = useState<string | null>(null);
	const [detailTaskId, setDetailTaskId] = useState<string | null>(null);
	const [page, setPage] = useState(1);

	const { data: projectData, isPending } = useGetProject(props.workspaceId, props.projectId);
	const project = projectData?.data;
	const { data: tasksData } = useGetTasks(props.workspaceId, { projectId: props.projectId, page, limit: 15 });
	const tasks = tasksData?.data.docs ?? [];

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
			<ProjectFormModal open={editOpen} setOpen={setEditOpen} workspaceId={props.workspaceId} project={project || null} />
			<TaskFormModal
				open={formOpen}
				setOpen={setFormOpen}
				workspaceId={props.workspaceId}
				task={formTask}
				parentId={parentId}
				defaultProjectId={props.projectId}
			/>
			<TaskDetailDrawer
				workspaceId={props.workspaceId}
				taskId={detailTaskId}
				setTaskId={setDetailTaskId}
				onEdit={openEdit}
				onCreateSubtask={(parent) => openCreate(parent)}
			/>

			<div className='mx-auto flex max-w-7xl flex-col gap-4 px-2 py-2 sm:px-6 lg:px-8'>
				<Link href={`/app/${props.workspaceId}/projects`} className='w-fit text-sm text-disabled hover:text-primary'>
					{`← ${t('Projects')}`}
				</Link>

				{isPending ? (
					<div className='py-16 text-center text-sm text-disabled'>{t('Loading')}...</div>
				) : !project ? (
					<div className='flex h-72 flex-col items-center justify-center gap-4 rounded-md border-2 border-gray-200'>
						<h3 className='text-lg font-semibold text-gray-800'>{`${t('No')} ${t('Project')} ${t('found')}`}</h3>
					</div>
				) : (
					<>
						<div className='rounded-lg p-2.5 shadow-lg ring-2 ring-gray-100'>
							<div className='flex flex-wrap items-center gap-2'>
								<h1 className='text-2xl font-bold'>{project.name}</h1>
								<Chip size='small' variant={projectStatusVariants[project.status] || 'primary'}>
									{t(project.status)}
								</Chip>
								<Button size='small' variant='simple' className='ml-auto' onClick={() => setEditOpen(true)}>
									{t('Edit')}
								</Button>
							</div>

							{project.description ? <p className='mt-1 text-sm text-disabled'>{project.description}</p> : null}
							{project.target_date ? (
								<div className='mt-2 text-xs text-disabled'>{`${t('Target date')}: ${formatDateTime(project.target_date)}`}</div>
							) : null}

							<div className='mt-3'>
								<div className='flex items-center justify-between text-xs text-disabled'>
									<span>{t('Progress')}</span>
									<span>{`${project.progress?.done || 0}/${project.progress?.total || 0} · ${project.progress?.percent || 0}%`}</span>
								</div>
								<div className='mt-1 h-2 w-full overflow-hidden rounded-full bg-skeletonLight'>
									<div className='h-full rounded-full bg-primary' style={{ width: `${project.progress?.percent || 0}%` }} />
								</div>
							</div>
						</div>

						<div className='flex flex-wrap items-center justify-between gap-2'>
							<h2 className='text-lg font-semibold'>{t('Tasks')}</h2>
							<Button size='small' onClick={() => openCreate()}>
								{t('New task')}
							</Button>
						</div>

						{tasks.length === 0 ? (
							<div className='flex h-72 flex-col items-center justify-center gap-4 rounded-md border-2 border-gray-200'>
								<div className='text-center'>
									<h3 className='text-lg font-semibold text-gray-800'>{`${t('No')} ${t('tasks')} ${t('found')}`}</h3>
									<p className='text-sm text-gray-500'>{t('Get started by creating one')}</p>
								</div>
								<Button size='small' onClick={() => openCreate()}>
									{t('New task')}
								</Button>
							</div>
						) : (
							<div className='grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3'>
								{tasks.map((task) => (
									<TaskCard
										key={task.id}
										{...task}
										workspaceId={props.workspaceId}
										onOpen={() => setDetailTaskId(task.id)}
										onEdit={() => openEdit(task)}
									/>
								))}
							</div>
						)}

						{tasksData ? (
							<Pagination
								page={tasksData.data.page}
								count={tasksData.data.count}
								limit={tasksData.data.limit}
								totalDocs={tasksData.data.totalDocs}
								hasNextPage={tasksData.data.hasNextPage}
								hasPreviousPage={tasksData.data.hasPreviousPage}
								onNextClick={() => setPage((prev) => prev + 1)}
								onPreviousClick={() => setPage((prev) => Math.max(1, prev - 1))}
							/>
						) : null}
					</>
				)}
			</div>
		</>
	);
}
