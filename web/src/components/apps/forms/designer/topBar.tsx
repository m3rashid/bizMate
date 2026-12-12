'use client';

import { useUpdateFormBodyMutation } from '@/api/forms/client';
import { validateFormBody } from '@/components/apps/forms/designer/logic';
import { FormElementType } from '@/components/apps/forms/renderer/types';
import { Button } from '@/components/lib/button';
import { Tooltip } from '@/components/lib/tooltip';
import { useFormDesigner } from '@/hooks/formDesigner';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { StringBoolean } from '@/utils/types';
import InformationCircleIcon from '@heroicons/react/24/outline/InformationCircleIcon';
import { useRouter } from 'next/navigation';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

type FormDesignerTopBarProps = {
	workspaceId: string;
	formId: string;
};

export function FormDesignerTopBar(props: FormDesignerTopBarProps) {
	const router = useRouter();
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const { viewType, changeViewType, formBody, undo, redo, canUndo, canRedo } = useFormDesigner();

	const { isPending, mutate: saveForm } = useUpdateFormBodyMutation(props.workspaceId, props.formId, {
		onSuccess: () => {
			window.localStorage.removeItem(`bizmate-form-designer-${props.formId}`);
			router.push(`/app/${props.workspaceId}/forms/${props.formId}/preview?page=1`);
		},
	});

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

		const checkCondition = (val?: StringBoolean | undefined) => (val && val === 'on' ? true : false);
		const form_body: FormElementType[] = formBody.map((el) => ({
			...el,
			props: { ...el.props, ...(el.props.required ? { required: checkCondition(el.props.required) } : {}) },
		}));
		saveForm({ form_body });
	}

	return (
		<div className='mb-2 flex w-full max-w-[650px] flex-wrap items-center justify-between gap-2 rounded-md border border-gray-200 bg-gray-100 px-2.5 py-1.5 shadow-sm'>
			<div className='flex items-center gap-2'>
				<Button
					size='small'
					variant='simple'
					disabled={isPending}
					onClick={() => changeViewType()}
					label={t(viewType === 'build' ? 'Show Preview' : 'Designer View')}
				/>

				<Tooltip label={t('Undo')}>
					<Button size='small' variant='simple' aria-label={t('Undo')} disabled={!canUndo} onClick={undo}>
						↶
					</Button>
				</Tooltip>
				<Tooltip label={t('Redo')}>
					<Button size='small' variant='simple' aria-label={t('Redo')} disabled={!canRedo} onClick={redo}>
						↷
					</Button>
				</Tooltip>
			</div>

			<div className='flex items-center gap-2'>
				<Button
					size='small'
					label={t('Save form')}
					disabled={!hasPermission('form', PERMISSION_UPDATE) || isPending || formBody.length === 0}
					onClick={handleSaveForm}
				/>
				<Tooltip
					label={
						<ul className='block list-disc pl-4'>
							<li className='list-item'>{t('Double click on any element to select')}</li>
							<li className='list-item'>{t('Click on the elements in the left panel to add to form')}</li>
							<li className='list-item'>{t('Drag elements to re-order')}</li>
							<li className='list-item'>{t('Set Extra properties for elements in the right panel')}</li>
						</ul>
					}
				>
					<InformationCircleIcon className='h-5 w-5' />
				</Tooltip>
			</div>
		</div>
	);
}
