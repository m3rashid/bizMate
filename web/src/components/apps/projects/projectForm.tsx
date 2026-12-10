'use client';

import { useCreateProjectMutation, useGetProject, useUpdateProjectMutation } from '@/api/projects/client';
import { useGetTaskMembers } from '@/api/tasks/client';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { Modal } from '@/components/lib/modal';
import { MultiSelectInput } from '@/components/lib/multiSelectInput';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { Project } from '@/utils/types';
import { FormEvent, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

function toLocalDateTime(iso?: string | null): string {
	if (!iso) return '';
	const date = new Date(iso);
	if (Number.isNaN(date.getTime())) return '';
	return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}

type ProjectFormState = {
	name: string;
	description: string;
	status: string;
	targetDate: string;
	members: string[];
};

const emptyForm: ProjectFormState = { name: '', description: '', status: 'active', targetDate: '', members: [] };

export function useProjectStatusOptions() {
	const { t } = useTranslation();
	return [
		{ value: 'active', label: t('Active') },
		{ value: 'paused', label: t('Paused') },
		{ value: 'completed', label: t('Completed') },
		{ value: 'archived', label: t('Archived') },
	];
}

export function ProjectFormModal(props: {
	open: boolean;
	setOpen: (open: boolean) => void;
	workspaceId: string;
	project?: Project | null;
	onSaved?: () => void;
}) {
	const { t } = useTranslation();
	const [form, setForm] = useState<ProjectFormState>(emptyForm);
	const statusOptions = useProjectStatusOptions();
	const { data: members } = useGetTaskMembers(props.workspaceId);
	const { data: projectDetail } = useGetProject(props.workspaceId, props.project?.id);

	useEffect(() => {
		if (!props.open) return;
		setForm({
			name: props.project?.name || '',
			description: props.project?.description || '',
			status: props.project?.status || 'active',
			targetDate: toLocalDateTime(props.project?.target_date),
			members: [],
		});
	}, [props.open, props.project]);

	// the list item has no members: load them before an edit can replace them
	useEffect(() => {
		if (!props.open || !projectDetail?.data) return;
		setForm((prev) => ({ ...prev, members: projectDetail.data.members.map((member) => member.id) }));
	}, [props.open, projectDetail?.data]);

	const { mutate: createProject, isPending: creating } = useCreateProjectMutation(props.workspaceId, {
		onSuccess: () => {
			props.setOpen(false);
			props.onSaved?.();
		},
	});
	const { mutate: updateProject, isPending: updating } = useUpdateProjectMutation(props.workspaceId, {
		onSuccess: () => {
			props.setOpen(false);
			props.onSaved?.();
		},
	});

	function set<K extends keyof ProjectFormState>(key: K, value: ProjectFormState[K]) {
		setForm((prev) => ({ ...prev, [key]: value }));
	}

	function handleSubmit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const name = form.name.trim();
		if (!name) {
			toast.error(t('Project name is required'));
			return;
		}
		const body = {
			name,
			description: form.description,
			status: form.status,
			target_date: form.targetDate ? new Date(form.targetDate).toISOString() : null,
			members: form.members,
		};
		if (props.project) updateProject({ ...body, id: props.project.id });
		else createProject(body);
	}

	return (
		<Modal open={props.open} setOpen={props.setOpen} title={props.project ? t('Edit project') : t('New project')}>
			<form className='flex h-full max-h-[75vh] flex-col gap-4 overflow-y-auto p-4' onSubmit={handleSubmit}>
				<Input name='name' label={t('Name')} required value={form.name} onChange={(e) => set('name', e.target.value)} />
				<TextAreaInput name='description' label={t('Description')} rows={3} value={form.description} onChange={(e) => set('description', e.target.value)} />

				<div className='grid grid-cols-1 gap-4 sm:grid-cols-2'>
					<SingleSelectInput label={t('Status')} name='status' value={form.status} options={statusOptions} onChange={(value) => set('status', value)} />
					<Input name='target_date' type='datetime-local' label={t('Target date')} value={form.targetDate} onChange={(e) => set('targetDate', e.target.value)} />
				</div>

				<MultiSelectInput
					name='members'
					label={t('Members')}
					options={(members?.data || []).map((member) => ({ value: member.id, label: member.name }))}
					value={form.members}
					onChange={(value) => set('members', value)}
				/>

				<div className='flex items-center justify-end gap-2 pt-2'>
					<Button type='button' variant='simple' size='small' onClick={() => props.setOpen(false)}>
						{t('Cancel')}
					</Button>
					<Button type='submit' size='small' disabled={creating || updating}>
						{props.project ? t('Update') : t('Create')}
					</Button>
				</div>
			</form>
		</Modal>
	);
}
