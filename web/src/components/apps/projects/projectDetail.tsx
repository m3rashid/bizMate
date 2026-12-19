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
import { EmptyState } from '@/components/lib/emptyState';
import { PageLoader } from '@/components/lib/loaders';
import { Pagination } from '@/components/lib/pagination';
import { Task, TaskDetail } from '@/utils/types';
import { useFormatDateTime } from '@/hooks/dateLocale';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_CREATE, PERMISSION_DELETE, PERMISSION_UPDATE } from '@/utils/constants';
import Link from '@/compat/link';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

export function ProjectDetailView(props: { workspaceId: string; projectId: string }) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const { hasPermission } = usePermission();
	const canCreateTask = hasPermission('task', PERMISSION_CREATE);
	const canUpdateTask = hasPermission('task', PERMISSION_UPDATE);
	const canDeleteTask = hasPermission('task', PERMISSION_DELETE);
	const canUpdateProject = hasPermission('project', PERMISSION_UPDATE);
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

			<div className='flex flex-col gap-4 py-2'>
				<Link href={`/app/${props.workspaceId}/projects`} className='text-disabled hover:text-primary w-fit text-sm'>
					{`← ${t('Projects')}`}
				</Link>

				{isPending ? (
					<PageLoader />
				) : !project ? (
					<EmptyState title={`${t('No')} ${t('Project')} ${t('found')}`} />
				) : (
					<>
						<div className='rounded-lg p-2.5 shadow-xs ring-1 ring-gray-100'>
							<div className='flex flex-wrap items-center gap-2'>
								<h1 className='text-2xl font-bold'>{project.name}</h1>
								<Chip size='small' variant={projectStatusVariants[project.status] || 'primary'}>
									{t(project.status)}
								</Chip>
								{canUpdateProject ? (
									<Button size='small' variant='simple' className='ms-auto' onClick={() => setEditOpen(true)}>
										{t('Edit')}
									</Button>
								) : null}
							</div>

							{project.description ? <p className='text-disabled mt-1 text-sm'>{project.description}</p> : null}
							{project.target_date ? (
								<div className='text-disabled mt-2 text-xs'>{`${t('Target date')}: ${formatDateTime(project.target_date)}`}</div>
							) : null}

							<div className='mt-3'>
								<div className='text-disabled flex items-center justify-between text-xs'>
									<span>{t('Progress')}</span>
									<span>{`${project.progress?.done || 0}/${project.progress?.total || 0} · ${project.progress?.percent || 0}%`}</span>
								</div>
								<div className='bg-skeletonLight mt-1 h-2 w-full overflow-hidden rounded-full'>
									<div className='bg-primary h-full rounded-full' style={{ width: `${project.progress?.percent || 0}%` }} />
								</div>
							</div>
						</div>

						<div className='flex flex-wrap items-center justify-between gap-2'>
							<h2 className='text-lg font-semibold'>{t('Tasks')}</h2>
							{canCreateTask ? (
								<Button size='small' onClick={() => openCreate()}>
									{t('New task')}
								</Button>
							) : null}
						</div>

						{tasks.length === 0 ? (
							<EmptyState
								title={`${t('No')} ${t('tasks')} ${t('found')}`}
								description={t('Get started by creating one')}
								action={
									canCreateTask ? (
										<Button size='small' onClick={() => openCreate()}>
											{t('New task')}
										</Button>
									) : undefined
								}
							/>
						) : (
							<div className='@vmd:grid-cols-2 @vxl:grid-cols-3 grid grid-cols-1 gap-4'>
								{tasks.map((task) => (
									<TaskCard
										key={task.id}
										{...task}
										workspaceId={props.workspaceId}
										onOpen={() => setDetailTaskId(task.id)}
										onEdit={canUpdateTask ? () => openEdit(task) : undefined}
										canDelete={canDeleteTask}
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
