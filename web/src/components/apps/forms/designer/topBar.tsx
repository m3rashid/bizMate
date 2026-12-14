'use client';

import { useGetSingleFormById, useUpdateFormBodyMutation, useUpdateFormMutation } from '@/api/forms/client';
import AddEditForm from '@/components/apps/forms/editForm';
import { toFormBodyPayload, validateFormBody } from '@/components/apps/forms/designer/logic';
import { FormElementType } from '@/components/apps/forms/renderer/types';
import { Button } from '@/components/lib/button';
import { Tooltip } from '@/components/lib/tooltip';
import { useFormDesigner } from '@/hooks/formDesigner';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { cn } from '@/utils/helpers';
import { Switch } from '@headlessui/react';
import ArrowUturnLeftIcon from '@heroicons/react/24/outline/ArrowUturnLeftIcon';
import ArrowUturnRightIcon from '@heroicons/react/24/outline/ArrowUturnRightIcon';
import InformationCircleIcon from '@heroicons/react/24/outline/InformationCircleIcon';
import { useRouter } from 'next/navigation';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

type FormDesignerTopBarProps = {
	workspaceId: string;
	formId: string;
};

type SaveState = 'idle' | 'unsaved' | 'saving' | 'saved' | 'error';

const AUTOSAVE_DELAY_MS = 1000;

export function FormDesignerTopBar(props: FormDesignerTopBarProps) {
	const router = useRouter();
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const { formBody, rootProps, undo, redo, canUndo, canRedo } = useFormDesigner();

	const { mutateAsync: autosave } = useUpdateFormBodyMutation(props.workspaceId, props.formId, { silent: true });

	// the form settings live outside the designer body: read them from the
	// cached form and save them through the regular update endpoint
	const { data: formRes } = useGetSingleFormById(props.workspaceId, props.formId);
	const { mutate: updateForm, isPending: updateFormPending } = useUpdateFormMutation(props.workspaceId, { onSuccess: () => {} });
	const form = formRes?.data;
	const [settingsOpen, setSettingsOpen] = useState(false);
	function setActive(active: boolean) {
		if (!form) return;
		// merge the in-progress button texts so toggling never saves stale copies
		updateForm({ ...form, submit_text: rootProps.submitText, cancel_text: rootProps.cancelText, active });
	}

	const [saveState, setSaveState] = useState<SaveState>('idle');
	const lastSaved = useRef<string | null>(null);
	const debounceTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
	const pending = useRef<{ formBody: FormElementType[]; submitText: string; cancelText: string } | null>(null);
	const saving = useRef(false);
	const navigateAfterSave = useRef(false);

	// one save at a time: a newer body waits until the in-flight request settles,
	// so an older response can never overwrite a newer one
	async function flush() {
		if (saving.current || !pending.current) return;
		saving.current = true;
		try {
			while (pending.current) {
				const body = pending.current;
				pending.current = null;

				const problem = validateFormBody(body.formBody, t);
				if (problem) {
					// an incomplete edit is not a failure: keep it as unsaved and
					// let the explicit Save button surface the validation message
					setSaveState('unsaved');
					navigateAfterSave.current = false;
					return;
				}

				setSaveState('saving');
				await autosave({ form_body: toFormBodyPayload(body.formBody), submit_text: body.submitText, cancel_text: body.cancelText });
				lastSaved.current = JSON.stringify(body);
				setSaveState('saved');
			}

			if (navigateAfterSave.current) {
				navigateAfterSave.current = false;
				router.push(`/app/${props.workspaceId}/forms/${props.formId}/preview?page=1`);
			}
		} catch {
			setSaveState('error');
			navigateAfterSave.current = false;
		} finally {
			saving.current = false;
		}
	}

	useEffect(() => {
		const snapshot = { formBody, submitText: rootProps.submitText, cancelText: rootProps.cancelText };
		const serialized = JSON.stringify(snapshot);
		// the body that arrives from the server is the baseline, not an edit
		if (lastSaved.current === null) {
			if (formBody.length === 0) return;
			lastSaved.current = serialized;
			return;
		}
		if (serialized === lastSaved.current || formBody.length === 0) return;

		setSaveState('unsaved');
		debounceTimer.current = setTimeout(() => {
			pending.current = snapshot;
			void flush();
		}, AUTOSAVE_DELAY_MS);
		return () => {
			if (debounceTimer.current) clearTimeout(debounceTimer.current);
		};
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [formBody, rootProps]);

	// a pending edit should still warn when the tab is closed mid-debounce
	useEffect(() => {
		function onBeforeUnload(e: BeforeUnloadEvent) {
			if (pending.current || saving.current) e.preventDefault();
		}
		window.addEventListener('beforeunload', onBeforeUnload);
		return () => window.removeEventListener('beforeunload', onBeforeUnload);
	}, []);

	useEffect(() => {
		function onKeyDown(e: KeyboardEvent) {
			if (!(e.metaKey || e.ctrlKey) || e.key.toLowerCase() !== 'z') return;
			e.preventDefault();
			if (e.shiftKey) redo();
			else undo();
		}
		window.addEventListener('keydown', onKeyDown);
		return () => window.removeEventListener('keydown', onKeyDown);
	}, [undo, redo]);

	function handleSaveForm() {
		if (!hasPermission('form', PERMISSION_UPDATE)) {
			toast.error(t('You do not have permission to update this form'));
			return;
		}

		if (formBody.length === 0) {
			toast.error(t('No form elements to save in the form'));
			return;
		}

		const problem = validateFormBody(formBody, t);
		if (problem) {
			toast.error(problem);
			return;
		}

		if (debounceTimer.current) clearTimeout(debounceTimer.current);
		navigateAfterSave.current = true;
		pending.current = { formBody, submitText: rootProps.submitText, cancelText: rootProps.cancelText };
		void flush();
	}

	const saveStateLabel: Record<SaveState, string> = {
		idle: '',
		unsaved: t('Unsaved changes'),
		saving: t('Saving...'),
		saved: t('Saved'),
		error: t('Could not save'),
	};

	return (
		<div className='mb-2 flex w-full flex-wrap items-center justify-between gap-2 rounded-md border border-gray-200 bg-gray-100 px-3 py-2 shadow-xs'>
			{form ? <AddEditForm open={settingsOpen} onClose={() => setSettingsOpen(false)} workspaceId={props.workspaceId} form={form} /> : null}
			<div className='flex items-center gap-2'>
				<Tooltip label={t('Undo')}>
					<Button size='small' variant='simple' aria-label={t('Undo')} disabled={!canUndo} onClick={undo}>
						<ArrowUturnLeftIcon className='h-5 w-5' />
					</Button>
				</Tooltip>
				<Tooltip label={t('Redo')}>
					<Button size='small' variant='simple' aria-label={t('Redo')} disabled={!canRedo} onClick={redo}>
						<ArrowUturnRightIcon className='h-5 w-5' />
					</Button>
				</Tooltip>
			</div>

			<div className='flex items-center gap-4'>
				<Button size='small' variant='simple' disabled={!form} onClick={() => setSettingsOpen(true)}>
					{t('Form Settings')}
				</Button>

				<div className='flex items-center gap-2'>
					<Switch
						checked={!!form?.active}
						disabled={!form || updateFormPending}
						onChange={setActive}
						className={cn(
							'relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-hidden focus:ring-2 focus:ring-indigo-600 focus:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50',
							form?.active ? 'bg-success' : 'bg-gray-200'
						)}
					>
						<span
							className={cn(
								'pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out',
								form?.active ? 'translate-x-4' : 'translate-x-0'
							)}
						/>
					</Switch>
					<span className='text-xs font-medium'>{t('Accepting responses')}</span>
				</div>

				<span aria-live='polite' className={saveState === 'error' ? 'text-danger text-xs font-medium' : 'text-disabled text-xs'}>
					{saveStateLabel[saveState]}
				</span>

				<Button
					size='small'
					label={t('Save & preview')}
					disabled={!hasPermission('form', PERMISSION_UPDATE) || saveState === 'saving' || formBody.length === 0}
					onClick={handleSaveForm}
				/>
				<Tooltip
					label={
						<ul className='block list-disc ps-4'>
							<li className='list-item'>{t('Click on any element to select')}</li>
							<li className='list-item'>{t('Click on the elements in the left panel to add to form')}</li>
							<li className='list-item'>{t('Drag elements to re-order')}</li>
							<li className='list-item'>{t('Set Extra properties for elements in the right panel')}</li>
						</ul>
					}
				>
					<InformationCircleIcon className='h-8 w-8' />
				</Tooltip>
			</div>
		</div>
	);
}
