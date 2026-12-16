'use client';

import { useGetProjects } from '@/api/projects/client';
import {
	SavedTaskView,
	TaskFilters,
	useBulkDeleteTasksMutation,
	useBulkUpdateTasksMutation,
	useCreateTaskLabelMutation,
	useCreateTaskSavedViewMutation,
	useDeleteTaskLabelMutation,
	useDeleteTaskSavedViewMutation,
	useGetTaskLabels,
	useGetTaskMembers,
	useGetTaskSavedViews,
	useGetTasks,
	useImportTasksMutation,
	exportTasksCsv,
} from '@/api/tasks/client';
import { TaskBoard } from '@/components/apps/tasks/taskBoard';
import { TaskCard } from '@/components/apps/tasks/taskCard';
import { TaskDetailDrawer } from '@/components/apps/tasks/taskDetail';
import { TaskFormModal } from '@/components/apps/tasks/taskForm';
import { useTaskStatusOptions } from '@/components/apps/tasks/taskMeta';
import { AlertDialog } from '@/components/lib/alertDialog';
import { Button } from '@/components/lib/button';
import { DataListHeader } from '@/components/lib/dataListHeader';
import { Input } from '@/components/lib/input';
import { EmptyState } from '@/components/lib/emptyState';
import { SkeletonCardList } from '@/components/lib/loaders';
import { Modal } from '@/components/lib/modal';
import { ModalFooter } from '@/components/lib/modalFooter';
import { Pagination } from '@/components/lib/pagination';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { PillButton, PillGroup } from '@/components/lib/tabs';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_CREATE, PERMISSION_DELETE, PERMISSION_EXPORT, PERMISSION_UPDATE } from '@/utils/constants';
import { Task, TaskDetail } from '@/utils/types';
import TableCellsIcon from '@heroicons/react/24/outline/TableCellsIcon';
import { useSearchParams } from 'next/navigation';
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
					{(data?.data || []).length === 0 ? <span className='text-disabled text-sm'>{t('No labels yet')}</span> : null}
					{(data?.data || []).map((label) => (
						<div key={label.id} className='bg-pageBg flex items-center justify-between rounded-md px-2 py-1 text-sm'>
							<span>{label.name}</span>
							<AlertDialog title={t('Are you sure?')} description={t('This action cannot be undone.')} confirmAction={() => deleteLabel(label.id)}>
								<button
									type='button'
									aria-label={`${t('Delete')} ${label.name}`}
									className='text-disabled hover:bg-dangerLight hover:text-danger rounded-md px-2'
								>
									&times;
								</button>
							</AlertDialog>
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
	const statusOptions = useTaskStatusOptions();
	const { hasPermission } = usePermission();
	const canCreate = hasPermission('task', PERMISSION_CREATE);
	const canUpdate = hasPermission('task', PERMISSION_UPDATE);
	const canDelete = hasPermission('task', PERMISSION_DELETE);
	const canExport = hasPermission('task', PERMISSION_EXPORT);

	const [formOpen, setFormOpen] = useState(false);
	const [formTask, setFormTask] = useState<TaskDetail | Task | null>(null);
	const [parentId, setParentId] = useState<string | null>(null);
	// the command palette deep-links a task as ?task=<id>
	const searchParams = useSearchParams();
	const [detailTaskId, setDetailTaskId] = useState<string | null>(searchParams.get('task'));
	const [labelsOpen, setLabelsOpen] = useState(false);
	const [saveViewOpen, setSaveViewOpen] = useState(false);
	const [viewName, setViewName] = useState('');
	const [importOpen, setImportOpen] = useState(false);
	const [importCsv, setImportCsv] = useState('');

	const [filters, setFilters] = useState<TaskFilters>({});
	const [filtersOpen, setFiltersOpen] = useState(false);
	const [boardView, setBoardView] = useState(false);
	const [page, setPage] = useState(1);
	const [searchInput, setSearchInput] = useState('');
	const [selected, setSelected] = useState<string[]>([]);
	const [bulkStatus, setBulkStatus] = useState('');

	const { data, isPending, isFetching, refetch } = useGetTasks(props.workspaceId, { ...filters, page, limit: boardView ? 200 : 15 });
	const { data: savedViews } = useGetTaskSavedViews(props.workspaceId);
	const { data: labels } = useGetTaskLabels(props.workspaceId);
	const { data: members } = useGetTaskMembers(props.workspaceId);
	const { data: projects } = useGetProjects(props.workspaceId, { limit: 100 });

	const { mutate: bulkUpdate } = useBulkUpdateTasksMutation(props.workspaceId);
	const { mutate: bulkDelete } = useBulkDeleteTasksMutation(props.workspaceId);
	const { mutate: createSavedView } = useCreateTaskSavedViewMutation(props.workspaceId);
	const { mutate: deleteSavedView } = useDeleteTaskSavedViewMutation(props.workspaceId);
	const { mutate: importTasks, isPending: importing } = useImportTasksMutation(props.workspaceId, {
		onSuccess: () => {
			setImportOpen(false);
			setImportCsv('');
		},
	});

	const tasks = data?.data.docs ?? [];
	const projectNameById = new Map((projects?.data.docs || []).map((project) => [project.id, project.name]));
	const activeFilterCount = [filters.status, filters.assigneeId, filters.labelId, filters.projectId].filter(Boolean).length;

	// deep links open the task drawer and pre-filter the list after hydration
	useEffect(() => {
		const params = new URLSearchParams(window.location.search);
		const taskParam = params.get('task');
		if (taskParam) setDetailTaskId(taskParam);
		const projectParam = params.get('project');
		if (projectParam) setFilters((prev) => ({ ...prev, projectId: projectParam }));
	}, []);

	// typing must not fire a request per keystroke
	useEffect(() => {
		const timer = setTimeout(() => {
			setFilters((prev) => ({ ...prev, search: searchInput || undefined }));
			setPage(1);
		}, 300);
		return () => clearTimeout(timer);
	}, [searchInput]);

	// the filters panel is not a modal, but Escape should still dismiss it
	useEffect(() => {
		if (!filtersOpen) return;
		const onKeyDown = (event: KeyboardEvent) => {
			if (event.key === 'Escape') setFiltersOpen(false);
		};
		window.addEventListener('keydown', onKeyDown);
		return () => window.removeEventListener('keydown', onKeyDown);
	}, [filtersOpen]);

	function updateFilters(next: Partial<TaskFilters>) {
		setFilters((prev) => ({ ...prev, ...next }));
		setPage(1);
		setSelected([]);
	}

	function applySavedView(view: SavedTaskView) {
		try {
			const parsed = JSON.parse(view.filters) as TaskFilters;
			setFilters(parsed);
			setSearchInput(parsed.search || '');
			setPage(1);
			setSelected([]);
		} catch {
			// a corrupted stored view is ignored rather than breaking the list
		}
	}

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

	function toggleSelected(taskId: string) {
		setSelected((prev) => (prev.includes(taskId) ? prev.filter((id) => id !== taskId) : [...prev, taskId]));
	}

	function submitSavedView(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const name = viewName.trim();
		if (!name) return;
		createSavedView(
			{ name, filters: JSON.stringify(filters) },
			{
				onSuccess: () => {
					setViewName('');
					setSaveViewOpen(false);
				},
			}
		);
	}

	return (
		<>
			<TaskFormModal
				open={formOpen}
				setOpen={setFormOpen}
				workspaceId={props.workspaceId}
				task={formTask}
				parentId={parentId}
				defaultProjectId={filters.projectId}
			/>
			<TaskDetailDrawer
				workspaceId={props.workspaceId}
				taskId={detailTaskId}
				setTaskId={setDetailTaskId}
				onEdit={openEdit}
				onCreateSubtask={(parent) => openCreate(parent)}
			/>
			<LabelsModal open={labelsOpen} setOpen={setLabelsOpen} workspaceId={props.workspaceId} />

			<Modal open={importOpen} setOpen={setImportOpen} title={t('Import tasks')}>
				<form
					className='flex flex-col gap-3 p-4'
					onSubmit={(e) => {
						e.preventDefault();
						if (importCsv.trim()) importTasks(importCsv);
					}}
				>
					<label className='flex cursor-pointer flex-col gap-1 text-sm'>
						<span className='font-medium'>{t('Choose a CSV file')}</span>
						<input
							type='file'
							accept='.csv,text/csv'
							onChange={async (e) => setImportCsv(await (e.target.files?.[0]?.text() ?? Promise.resolve('')))}
						/>
					</label>
					{importCsv ? <pre className='bg-pageBg text-disabled max-h-40 overflow-auto rounded p-2 text-xs'>{importCsv.slice(0, 800)}</pre> : null}
					<ModalFooter>
						<Button type='submit' size='small' disabled={!importCsv.trim() || importing}>
							{t('Import')}
						</Button>
					</ModalFooter>
				</form>
			</Modal>

			<Modal open={saveViewOpen} setOpen={setSaveViewOpen} title={t('Save view')}>
				<form className='flex flex-col gap-3 p-4' onSubmit={submitSavedView}>
					<Input name='view_name' label={t('View name')} required value={viewName} onChange={(e) => setViewName(e.target.value)} />
					<ModalFooter>
						<Button type='submit' size='small'>
							{t('Save')}
						</Button>
					</ModalFooter>
				</form>
			</Modal>

			<div className='flex flex-col gap-4 py-2'>
				<DataListHeader
					title={t('Tasks')}
					description={t('Plan, track and finish the work of your team')}
					workspaceId={props.workspaceId}
					isFetching={isFetching}
					refetch={refetch}
					otherActions={
						canExport || canCreate || canUpdate ? (
							<div className='flex flex-wrap items-center gap-2'>
								{canExport ? (
									<Button
										size='small'
										variant='sucess'
										LeftIcon={<TableCellsIcon className='h-5 w-5' />}
										onClick={() => exportTasksCsv(props.workspaceId)}
									>
										{t('Export')}
									</Button>
								) : null}
								{canCreate ? (
									<>
										<Button size='small' variant='simple' onClick={() => setImportOpen(true)}>
											{t('Import')}
										</Button>
										<Button size='small' onClick={() => openCreate()}>
											{t('New task')}
										</Button>
									</>
								) : null}
								{canUpdate ? (
									<Button size='small' variant='simple' onClick={() => setLabelsOpen(true)}>
										{t('Labels')}
									</Button>
								) : null}
							</div>
						) : undefined
					}
				/>

				<div className='flex flex-wrap items-center gap-2'>
					<PillGroup>
						<PillButton active={!filters.assigneeId} onClick={() => updateFilters({ assigneeId: undefined })}>
							{t('All tasks')}
						</PillButton>
						<PillButton active={filters.assigneeId === 'me'} onClick={() => updateFilters({ assigneeId: 'me' })}>
							{t('My tasks')}
						</PillButton>
					</PillGroup>
					<div className='ms-auto flex flex-wrap items-center gap-2'>
						<PillGroup>
							<PillButton active={boardView} onClick={() => setBoardView((prev) => !prev)}>
								{boardView ? t('List') : t('Board')}
							</PillButton>
							<PillButton active={filtersOpen} onClick={() => setFiltersOpen((prev) => !prev)}>
								{activeFilterCount ? `${t('Filters')} (${activeFilterCount})` : t('Filters')}
							</PillButton>
						</PillGroup>
						<div className='w-full sm:w-64'>
							<Input name='search' placeholder={t('Search tasks')} value={searchInput} onChange={(e) => setSearchInput(e.target.value)} />
						</div>
					</div>
				</div>

				{filtersOpen ? (
					<div className='grid grid-cols-2 gap-2 rounded-lg border border-gray-200 p-3 lg:grid-cols-4'>
						<SingleSelectInput
							name='status_filter'
							label={t('Status')}
							value={filters.status || ''}
							options={[{ value: '', label: t('All') }, ...statusOptions]}
							onChange={(value) => updateFilters({ status: value || undefined })}
						/>
						<SingleSelectInput
							name='assignee_filter'
							label={t('Assignee')}
							value={filters.assigneeId || ''}
							options={[
								{ value: '', label: t('Anyone') },
								{ value: 'me', label: t('Me') },
								...(members?.data || []).map((member) => ({ value: member.id, label: member.name })),
							]}
							onChange={(value) => updateFilters({ assigneeId: value || undefined })}
						/>
						<SingleSelectInput
							name='label_filter'
							label={t('Label')}
							value={filters.labelId || ''}
							options={[{ value: '', label: t('All') }, ...(labels?.data || []).map((label) => ({ value: label.id, label: label.name }))]}
							onChange={(value) => updateFilters({ labelId: value || undefined })}
						/>
						<SingleSelectInput
							name='project_filter'
							label={t('Project')}
							value={filters.projectId || ''}
							options={[
								{ value: '', label: t('All') },
								...(projects?.data.docs || []).map((project) => ({ value: project.id, label: project.name })),
							]}
							onChange={(value) => updateFilters({ projectId: value || undefined })}
						/>
					</div>
				) : null}

				<div className='flex flex-wrap items-center gap-2'>
					{(savedViews?.data || []).map((view) => (
						<div key={view.id} className='bg-pageBg flex items-center gap-1 rounded-full px-3 py-1 text-sm'>
							<button type='button' className='hover:underline' onClick={() => applySavedView(view)}>
								{view.name}
							</button>
							<AlertDialog title={t('Are you sure?')} description={t('This action cannot be undone.')} confirmAction={() => deleteSavedView(view.id)}>
								<button type='button' aria-label={`${t('Delete')} ${view.name}`} className='text-disabled hover:text-danger'>
									&times;
								</button>
							</AlertDialog>
						</div>
					))}
					<Button size='small' variant='simple' onClick={() => setSaveViewOpen(true)}>
						{t('Save view')}
					</Button>
				</div>

				{selected.length > 0 ? (
					<div className='bg-primaryLight flex flex-wrap items-center gap-2 rounded-lg p-2'>
						<span className='text-sm font-semibold'>{`${selected.length} ${t('selected')}`}</span>
						{canUpdate ? (
							<>
								<div className='w-44'>
									<SingleSelectInput name='bulk_status' value={bulkStatus} options={statusOptions} onChange={setBulkStatus} />
								</div>
								<Button
									size='small'
									disabled={!bulkStatus}
									onClick={() =>
										bulkUpdate(
											{ ids: selected, action: 'status', status: bulkStatus },
											{
												onSuccess: () => {
													setSelected([]);
													setBulkStatus('');
												},
											}
										)
									}
								>
									{t('Apply')}
								</Button>
							</>
						) : null}
						{canDelete ? (
							<AlertDialog
								title={t('Are you sure?')}
								description={t('Are you sure you want to delete the selected tasks?')}
								confirmAction={() => {
									bulkDelete(selected);
									setSelected([]);
								}}
							>
								<Button size='small' variant='danger'>
									{t('Delete')}
								</Button>
							</AlertDialog>
						) : null}
						<Button size='small' variant='simple' onClick={() => setSelected([])}>
							{t('Clear')}
						</Button>
					</div>
				) : null}

				{isPending ? (
					<SkeletonCardList contentLength={6} />
				) : boardView ? (
					<TaskBoard workspaceId={props.workspaceId} tasks={tasks} onOpenTask={setDetailTaskId} projectNameById={projectNameById} />
				) : tasks.length === 0 ? (
					<EmptyState
						title={`${t('No')} ${t('tasks')} ${t('found')}`}
						description={t('Get started by creating one')}
						action={
							canCreate ? (
								<Button size='small' onClick={() => openCreate()}>
									{t('New task')}
								</Button>
							) : undefined
						}
					/>
				) : (
					<div className='grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3'>
						{tasks.map((task) => (
							<TaskCard
								key={task.id}
								{...task}
								workspaceId={props.workspaceId}
								projectName={task.project_id ? projectNameById.get(task.project_id) : undefined}
								selectable
								selected={selected.includes(task.id)}
								onSelect={() => toggleSelected(task.id)}
								onOpen={() => setDetailTaskId(task.id)}
								onEdit={canUpdate ? () => openEdit(task) : undefined}
								canDelete={canDelete}
							/>
						))}
					</div>
				)}

				{!boardView && data ? (
					<Pagination
						page={data.data.page}
						count={data.data.count}
						limit={data.data.limit}
						totalDocs={data.data.totalDocs}
						hasNextPage={data.data.hasNextPage}
						hasPreviousPage={data.data.hasPreviousPage}
						onNextClick={() => setPage((prev) => prev + 1)}
						onPreviousClick={() => setPage((prev) => Math.max(1, prev - 1))}
					/>
				) : null}
			</div>
		</>
	);
}
