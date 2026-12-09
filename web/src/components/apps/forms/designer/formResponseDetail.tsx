'use client';

import {
	useAddFormResponseNoteMutation,
	useDeleteFormResponseMutation,
	useDeleteFormResponseNoteMutation,
	useExportFormResponseMutation,
	useGetSingleFormResponseQuery,
} from '@/api/forms/formResponses';
import { AlertDialog } from '@/components/lib/alertDialog';
import { Button } from '@/components/lib/button';
import { Drawer } from '@/components/lib/drawer';
import { PageLoader } from '@/components/lib/loaders';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_DELETE, PERMISSION_EXPORT, PERMISSION_UPDATE } from '@/utils/constants';
import { Form } from '@/utils/types';
import { format } from 'date-fns';
import dynamic from 'next/dynamic';
import { FormEvent, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { parseFormFields } from './parseFormResponseFields';

const ShowRichText = dynamic(() => import('@/components/lib/showRichText').then((mod) => mod.ShowRichText), { ssr: false });

function renderAnswer(value: unknown, t: (key: string) => string): string {
	if (value === null || value === undefined || value === '') return '-';
	if (typeof value === 'boolean') return value ? t('Yes') : t('No');
	if (Array.isArray(value)) return value.map((item) => (typeof item === 'object' ? JSON.stringify(item) : String(item))).join(', ');
	if (typeof value === 'object') return JSON.stringify(value);
	return String(value);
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
	const { hasPermission } = usePermission();
	const { data, isPending } = useGetSingleFormResponseQuery(props.workspaceId, props.formId, props.responseId);
	const addNote = useAddFormResponseNoteMutation(props.workspaceId, props.formId, props.responseId ?? '');
	const deleteNote = useDeleteFormResponseNoteMutation(props.workspaceId, props.formId, props.responseId ?? '');
	const deleteResponse = useDeleteFormResponseMutation(props.workspaceId, props.formId);
	const [note, setNote] = useState('');

	const formFields = useMemo(() => parseFormFields(props.form.form_body), [props.form.form_body]);
	const response = data?.data;
	const canUpdate = hasPermission('form_responses', PERMISSION_UPDATE);
	const canDelete = hasPermission('form_responses', PERMISSION_DELETE);
	const canExport = hasPermission('form_responses', PERMISSION_EXPORT);

	const exportFields = ['id', 'form_id', 'created_at', 'device_ip', ...Object.keys(formFields)];
	const exportResponse = useExportFormResponseMutation(props.workspaceId, props.formId, props.responseId ?? '', exportFields);

	function onAddNote(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const body = note.trim();
		if (!body) return;
		addNote.mutate(body, { onSuccess: () => setNote('') });
	}

	return (
		<Drawer open={props.open} setOpen={props.setOpen} from='right' title={t('Response details')} className='max-w-2xl'>
			{isPending || !props.responseId ? (
				<PageLoader />
			) : !response ? (
				<div className='p-4 text-sm text-disabled'>{t('Response not found')}</div>
			) : (
				<div className='flex h-[calc(100vh-53px)] flex-col overflow-y-auto'>
					<div className='flex flex-col gap-6 p-4'>
						<section className='flex flex-col gap-2'>
							<h3 className='text-sm font-semibold uppercase text-disabled'>{t('Metadata')}</h3>
							<dl className='grid grid-cols-1 gap-2 text-sm sm:grid-cols-2'>
								<div>
									<dt className='text-disabled'>{t('Submitted at')}</dt>
									<dd>{format(new Date(response.created_at), 'dd MMM, yyyy - hh:mm aa')}</dd>
								</div>
								<div>
									<dt className='text-disabled'>{t('Submitted by')}</dt>
									<dd className='break-all'>{response.created_by_id || t('Anonymous')}</dd>
								</div>
								<div>
									<dt className='text-disabled'>{t('Device IP')}</dt>
									<dd>{response.device_ip || '-'}</dd>
								</div>
							</dl>
						</section>

						<section className='flex flex-col gap-3'>
							<h3 className='text-sm font-semibold uppercase text-disabled'>{t('Answers')}</h3>
							{Object.entries(formFields).map(([name, [label, , isRichTextField]]) => {
								const value = (response.response as Record<string, unknown>)?.[name];
								return (
									<div key={name} className='rounded-md border border-borderColor p-3'>
										<p className='text-xs font-semibold text-disabled'>{label}</p>
										{isRichTextField && typeof value === 'string' ? (
											<ShowRichText data={value} className='my-0 border-0 p-0 shadow-none' />
										) : (
											<p className='whitespace-pre-wrap break-words text-sm'>{renderAnswer(value, t)}</p>
										)}
									</div>
								);
							})}
						</section>

						<section className='flex flex-col gap-3'>
							<h3 className='text-sm font-semibold uppercase text-disabled'>{t('Internal notes')}</h3>
							{(response.notes ?? []).length === 0 ? (
								<p className='text-sm text-disabled'>{t('No notes yet')}</p>
							) : (
								(response.notes ?? []).map((item) => (
									<div key={item.id} className='flex items-start justify-between gap-3 rounded-md bg-gray-50 p-3'>
										<div className='min-w-0'>
											<p className='whitespace-pre-wrap break-words text-sm'>{item.body}</p>
											<p className='mt-1 text-xs text-disabled'>
												{format(new Date(item.created_at), 'dd MMM, yyyy - hh:mm aa')} · {item.created_by_id}
											</p>
										</div>
										{canUpdate ? (
											<Button size='small' variant='simple' onClick={() => deleteNote.mutate(item.id)}>
												{t('Delete')}
											</Button>
										) : null}
									</div>
								))
							)}

							{canUpdate ? (
								<form onSubmit={onAddNote} className='flex flex-col gap-2'>
									<TextAreaInput name='note' aria-label={t('Add note')} placeholder={t('Add note')} value={note} onChange={(e) => setNote(e.target.value)} maxLength={2000} />
									<Button type='submit' size='small' className='self-start' disabled={!note.trim()}>
										{t('Add note')}
									</Button>
								</form>
							) : null}
						</section>
					</div>

					<div className='mt-auto flex items-center justify-end gap-2 border-t border-borderColor p-4'>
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
	);
}
