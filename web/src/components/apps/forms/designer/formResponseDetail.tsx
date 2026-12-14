'use client';

import { useCreateCalendarEventMutation } from '@/api/calendar/clients';
import { baseUrl } from '@/api/config';
import {
	useAddFormResponseNoteMutation,
	useDeleteFormResponseMutation,
	useDeleteFormResponseNoteMutation,
	useExportFormResponseMutation,
	useGetSingleFormResponseQuery,
	useUpdateFormResponseMutation,
} from '@/api/forms/formResponses';
import { useCreateTaskMutation } from '@/api/tasks/client';
import { useGetWorkspaceMembersQuery, workspaceMemberOptions } from '@/api/workspaces/client';
import { AlertDialog } from '@/components/lib/alertDialog';
import { AssetThumbnail } from '@/components/lib/assetThumbnail';
import { Button } from '@/components/lib/button';
import { Drawer } from '@/components/lib/drawer';
import { Input } from '@/components/lib/input';
import { PageLoader } from '@/components/lib/loaders';
import { Modal } from '@/components/lib/modal';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { PillButton, PillGroup } from '@/components/lib/tabs';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { FormElementType } from '@/components/apps/forms/renderer/types';
import { flattenFormBody, isElementVisible } from '@/components/apps/forms/designer/logic';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_CREATE, PERMISSION_DELETE, PERMISSION_EXPORT, PERMISSION_UPDATE } from '@/utils/constants';
import { Form } from '@/utils/types';
import { useFormatDateTime } from '@/hooks/dateLocale';
import dynamic from 'next/dynamic';
import { FormEvent, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';
import { parseFormFields } from './parseFormResponseFields';

const ShowRichText = dynamic(() => import('@/components/lib/showRichText').then((mod) => mod.ShowRichText), { ssr: false });

const responseStatuses = ['new', 'reviewed', 'archived'];

function renderAnswer(value: unknown, t: (key: string) => string): string {
	if (value === null || value === undefined || value === '') return '-';
	if (typeof value === 'boolean') return value ? t('Yes') : t('No');
	if (Array.isArray(value)) return value.map((item) => (typeof item === 'object' ? JSON.stringify(item) : String(item))).join(', ');
	if (typeof value === 'object') return JSON.stringify(value);
	return String(value);
}

function parseResponseAnswers(value: string | Record<string, unknown> | undefined): Record<string, unknown> | undefined {
	if (!value) return undefined;
	if (typeof value === 'string') {
		try {
			return JSON.parse(value) as Record<string, unknown>;
		} catch {
			return undefined;
		}
	}
	return value;
}

function dateFieldNames(elements: FormElementType[]): Set<string> {
	const names = new Set<string>();
	const walk = (items: FormElementType[]) => {
		for (const element of items) {
			if (element.name === 'dateInput' && element.props?.name) names.add(element.props.name as string);
			if (element.children?.length) walk(element.children);
		}
	};
	walk(elements);
	return names;
}

function fileFieldNames(elements: FormElementType[]): Set<string> {
	const names = new Set<string>();
	const walk = (items: FormElementType[]) => {
		for (const element of items) {
			if (element.name === 'fileUploadInput' && element.props?.name) names.add(element.props.name as string);
			if (element.children?.length) walk(element.children);
		}
	};
	walk(elements);
	return names;
}

function toDateTimeLocal(date: Date): string {
	const local = new Date(date.getTime() - date.getTimezoneOffset() * 60000);
	return local.toISOString().slice(0, 16);
}

export type FormResponseDetailProps = {
	workspaceId: string;
	formId: string;
	form: Form;
	responseId: string | null;
	open: boolean;
	setOpen: (value: boolean) => void;
};

export function FormResponseDetail(props: FormResponseDetailProps) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const { hasPermission } = usePermission();
	const { data, isPending } = useGetSingleFormResponseQuery(props.workspaceId, props.formId, props.responseId);
	const { data: workspaceMembers } = useGetWorkspaceMembersQuery(props.workspaceId);
	const memberNameById = useMemo(() => new Map((workspaceMembers?.data ?? []).map((member) => [member.id, member.name])), [workspaceMembers]);
	const memberName = (id?: string | null) => (id ? (memberNameById.get(id) ?? id) : null);
	const addNote = useAddFormResponseNoteMutation(props.workspaceId, props.formId, props.responseId ?? '');
	const deleteNote = useDeleteFormResponseNoteMutation(props.workspaceId, props.formId, props.responseId ?? '');
	const deleteResponse = useDeleteFormResponseMutation(props.workspaceId, props.formId);
	const updateResponse = useUpdateFormResponseMutation(props.workspaceId, props.formId, props.responseId ?? '');
	const createEvent = useCreateCalendarEventMutation(props.workspaceId);
	const createTask = useCreateTaskMutation(props.workspaceId, { onSuccess: () => toast.success(t('Task created from response')) });
	const [note, setNote] = useState('');
	const [schedule, setSchedule] = useState<{ label: string; start: Date } | null>(null);

	const formFields = useMemo(() => parseFormFields(props.form.form_body), [props.form.form_body]);
	const dateFields = useMemo(() => dateFieldNames(props.form.form_body), [props.form.form_body]);
	const fileFields = useMemo(() => fileFieldNames(props.form.form_body), [props.form.form_body]);
	const response = data?.data;
	const answers = useMemo(() => parseResponseAnswers(response?.response) ?? {}, [response?.response]);
	// answers to fields hidden by the submitted answers are kept: mark them so
	// reviewers can tell them apart from what the respondent was asked
	const hiddenFields = useMemo(() => {
		const hidden = new Set<string>();
		for (const element of flattenFormBody(props.form.form_body)) {
			const name = element.props?.name as string | undefined;
			if (name && !isElementVisible(element, answers)) hidden.add(name);
		}
		return hidden;
	}, [props.form.form_body, answers]);
	const status = response?.status || 'new';
	const canUpdate = hasPermission('form_responses', PERMISSION_UPDATE);
	const canDelete = hasPermission('form_responses', PERMISSION_DELETE);
	const canExport = hasPermission('form_responses', PERMISSION_EXPORT);
	const canCreateTask = hasPermission('task', PERMISSION_CREATE);

	const exportFields = ['id', 'form_id', 'created_at', 'device_ip', ...Object.keys(formFields)];
	const exportResponse = useExportFormResponseMutation(props.workspaceId, props.formId, props.responseId ?? '', exportFields);

	function onAddNote(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const body = note.trim();
		if (!body) return;
		addNote.mutate(body, { onSuccess: () => setNote('') });
	}

	function onSchedule(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.currentTarget).entries()) as Record<string, string>;
		const start = new Date(formData.start_time);
		const end = new Date(formData.end_time);
		if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime()) || end <= start) {
			toast.error(t('End time must be after start time'));
			return;
		}
		createEvent.mutate(
			{
				name: formData.name,
				description: formData.description || '',
				is_private: false,
				start_time: start.toISOString(),
				end_time: end.toISOString(),
			},
			{ onSuccess: (created) => (created && created.success ? setSchedule(null) : undefined) }
		);
	}

	return (
		<>
			<Drawer open={props.open} setOpen={props.setOpen} from='right' title={t('Response details')} className='max-w-2xl'>
				{isPending || !props.responseId ? (
					<PageLoader />
				) : !response ? (
					<div className='text-disabled p-4 text-sm'>{t('Response not found')}</div>
				) : (
					<div className='flex h-[calc(100vh-53px)] flex-col overflow-y-auto'>
						<div className='flex flex-col gap-6 p-4'>
							<section className='flex flex-col gap-2'>
								<h3 className='text-disabled text-sm font-semibold uppercase'>{t('Metadata')}</h3>
								<dl className='grid grid-cols-1 gap-2 text-sm sm:grid-cols-2'>
									<div>
										<dt className='text-disabled'>{t('Submitted at')}</dt>
										<dd>{formatDateTime(response.created_at)}</dd>
									</div>
									<div>
										<dt className='text-disabled'>{t('Submitted by')}</dt>
										<dd className='break-all'>{memberName(response.created_by_id) ?? t('Anonymous')}</dd>
									</div>
									<div>
										<dt className='text-disabled'>{t('Device IP')}</dt>
										<dd>{response.device_ip || '-'}</dd>
									</div>
									{response.duplicate_of ? (
										<div>
											<dt className='text-disabled'>{t('Duplicate of')}</dt>
											<dd className='break-all'>{response.duplicate_of}</dd>
										</div>
									) : null}
								</dl>

								<PillGroup className='mt-2'>
									{responseStatuses.map((item) => (
										<PillButton
											key={item}
											active={status === item}
											disabled={!canUpdate}
											onClick={() => updateResponse.mutate({ status: item })}
											className='capitalize'
										>
											{t(item.charAt(0).toUpperCase() + item.slice(1))}
										</PillButton>
									))}
								</PillGroup>

								<SingleSelectInput
									name='assignee'
									label={t('Assignee')}
									disabled={!canUpdate}
									value={response.assignee_id ?? ''}
									onChange={(value) => updateResponse.mutate({ assignee_id: value })}
									options={[{ label: t('Unassigned'), value: '' }, ...workspaceMemberOptions(workspaceMembers?.data ?? [])]}
								/>
							</section>

							<section className='flex flex-col gap-3'>
								<h3 className='text-disabled text-sm font-semibold uppercase'>{t('Answers')}</h3>
								{Object.entries(formFields).map(([name, [label, , isRichTextField]]) => {
									const value = (response.response as Record<string, unknown>)?.[name];
									const canSchedule = dateFields.has(name) && typeof value === 'string' && !Number.isNaN(new Date(value).getTime());
									const hiddenButAnswered = hiddenFields.has(name) && value !== undefined && value !== '';
									return (
										<div
											key={name}
											className={`rounded-md border p-3 ${hiddenButAnswered ? 'border-borderColor border-dashed bg-gray-50' : 'border-borderColor'}`}
										>
											<p className='text-disabled text-xs font-semibold'>
												{label}
												{hiddenButAnswered ? (
													<span className='ml-2 rounded bg-gray-200 px-1.5 py-0.5 text-[10px] uppercase'>{t('Hidden by logic')}</span>
												) : null}
											</p>
											{isRichTextField && typeof value === 'string' ? (
												<ShowRichText data={value} className='my-0 border-0 p-0 shadow-none' />
											) : (
												<p className='text-sm break-words whitespace-pre-wrap'>{renderAnswer(value, t)}</p>
											)}
											{canSchedule ? (
												<Button
													size='small'
													variant='simple'
													className='mt-2'
													onClick={() => setSchedule({ label, start: new Date(value as string) })}
												>
													{t('Schedule to calendar')}
												</Button>
											) : null}
											{fileFields.has(name) && typeof value === 'string' && value ? (
												<div className='mt-2 flex items-center gap-2'>
													<AssetThumbnail src={`${baseUrl}/${props.workspaceId}/forms/file/${value}/thumbnail`} name={label} />
													<a
														className='text-primary text-sm font-medium hover:underline'
														href={`${baseUrl}/${props.workspaceId}/forms/file/${value}`}
													>
														{t('Download file')}
													</a>
												</div>
											) : null}
										</div>
									);
								})}
							</section>

							<section className='flex flex-col gap-3'>
								<h3 className='text-disabled text-sm font-semibold uppercase'>{t('Internal notes')}</h3>
								{(response.notes ?? []).length === 0 ? (
									<p className='text-disabled text-sm'>{t('No notes yet')}</p>
								) : (
									(response.notes ?? []).map((item) => (
										<div key={item.id} className='flex items-start justify-between gap-3 rounded-md bg-gray-50 p-3'>
											<div className='min-w-0'>
												<p className='text-sm break-words whitespace-pre-wrap'>{item.body}</p>
												<p className='text-disabled mt-1 text-xs'>
													{formatDateTime(item.created_at)} · {memberName(item.created_by_id) ?? t('Anonymous')}
												</p>
											</div>
											{canUpdate ? (
												<AlertDialog
													title={t('Are you sure?')}
													description={t('This action cannot be undone.')}
													confirmAction={() => deleteNote.mutate(item.id)}
												>
													<Button size='small' variant='simple'>
														{t('Delete')}
													</Button>
												</AlertDialog>
											) : null}
										</div>
									))
								)}

								{canUpdate ? (
									<form onSubmit={onAddNote} className='flex flex-col gap-2'>
										<TextAreaInput
											name='note'
											aria-label={t('Add note')}
											placeholder={t('Add note')}
											value={note}
											onChange={(e) => setNote(e.target.value)}
											maxLength={2000}
										/>
										<Button type='submit' size='small' className='self-start' disabled={!note.trim()}>
											{t('Add note')}
										</Button>
									</form>
								) : null}
							</section>
						</div>

						<div className='border-borderColor mt-auto flex items-center justify-end gap-2 border-t p-4'>
							{canCreateTask && response ? (
								<Button
									size='small'
									variant='simple'
									onClick={() => {
										const answers = parseResponseAnswers(response.response);
										const description = Object.entries(formFields)
											.map(([name, [label]]) => `${label}: ${renderAnswer(answers?.[name], t)}`)
											.join('\n');
										createTask.mutate({
											title: `${props.form.title} - ${t('Response')}`,
											description,
											status: 'todo',
											priority: 0,
											assignees: response.assignee_id ? [response.assignee_id] : [],
											source_type: 'form_response',
											source_id: props.responseId || undefined,
										});
									}}
								>
									{t('Create task')}
								</Button>
							) : null}
							{canExport ? (
								<Button size='small' variant='simple' onClick={() => exportResponse.mutate()} disabled={exportResponse.isPending}>
									{t('Export response')}
								</Button>
							) : null}
							{canDelete ? (
								<AlertDialog
									title={t('Delete response')}
									description={t('Delete this response? This cannot be undone.')}
									confirmLabel={t('Delete response')}
									confirmAction={() => deleteResponse.mutate(props.responseId!, { onSuccess: () => props.setOpen(false) })}
								>
									<Button size='small' variant='danger'>
										{t('Delete response')}
									</Button>
								</AlertDialog>
							) : null}
						</div>
					</div>
				)}
			</Drawer>

			<Modal open={!!schedule} setOpen={() => setSchedule(null)} title={t('Schedule to calendar')}>
				{schedule ? (
					<form className='flex flex-col gap-3 p-4' onSubmit={onSchedule}>
						<Input name='name' label={t('Event name')} defaultValue={`${props.form.title} - ${schedule.label}`} required maxLength={100} />
						<Input name='start_time' type='datetime-local' label={t('Start time')} defaultValue={toDateTimeLocal(schedule.start)} required />
						<Input
							name='end_time'
							type='datetime-local'
							label={t('End time')}
							defaultValue={toDateTimeLocal(new Date(schedule.start.getTime() + 60 * 60 * 1000))}
							required
						/>
						<TextAreaInput name='description' label={t('Description')} maxLength={2000} />
						<div className='flex justify-end gap-2'>
							<Button type='button' size='small' variant='simple' onClick={() => setSchedule(null)}>
								{t('Cancel')}
							</Button>
							<Button type='submit' size='small'>
								{t('Save')}
							</Button>
						</div>
					</form>
				) : null}
			</Modal>
		</>
	);
}
