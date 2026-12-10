'use client';

import { useCreateFromTemplateMutation, useGetWorkflowTemplates } from '@/api/workflows/client';
import { Button } from '@/components/lib/button';
import { Modal } from '@/components/lib/modal';
import { PageLoader } from '@/components/lib/loaders';
import { Workflow } from '@/utils/types';
import { useTranslation } from 'react-i18next';
import { triggerOptions } from './meta';

export function WorkflowTemplateGallery(props: {
	open: boolean;
	setOpen: (open: boolean) => void;
	workspaceId: string;
	onCreated?: (workflow: Workflow) => void;
}) {
	const { t } = useTranslation();
	const { data, isPending } = useGetWorkflowTemplates(props.workspaceId);
	const { mutate: createFromTemplate, isPending: creating } = useCreateFromTemplateMutation(props.workspaceId, {
		onSuccess: (workflow) => {
			props.setOpen(false);
			props.onCreated?.(workflow);
		},
	});

	const templates = data?.data ?? [];
	const triggers = triggerOptions(t);

	return (
		<Modal open={props.open} setOpen={props.setOpen} title={t('Workflow templates')} className='max-w-2xl'>
			<div className='flex max-h-[70vh] flex-col gap-3 overflow-y-auto p-4'>
				<p className='text-sm text-disabled'>{t('Start from a ready recipe and edit it to fit your workspace.')}</p>
				{isPending ? (
					<PageLoader />
				) : (
					templates.map((template) => (
						<div key={template.id} className='flex flex-col gap-2 rounded-md border border-cardBorder p-3'>
							<div className='flex flex-wrap items-center justify-between gap-2'>
								<h3 className='font-semibold'>{template.name}</h3>
								<span className='text-xs text-disabled'>{triggers.find((trigger) => trigger.value === template.trigger_type)?.label ?? template.trigger_type}</span>
							</div>
							<p className='text-sm'>{template.description}</p>
							<div className='flex items-center justify-between gap-2'>
								<span className='text-xs text-disabled'>{t('{{count}} actions', { count: template.actions.length })}</span>
								<Button type='button' size='small' disabled={creating} onClick={() => createFromTemplate(template.id)}>
									{t('Use template')}
								</Button>
							</div>
						</div>
					))
				)}
			</div>
		</Modal>
	);
}
