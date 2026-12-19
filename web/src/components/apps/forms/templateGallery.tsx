import { useNavigate } from '@tanstack/react-router';

import { useCreateFormMutation } from '@/api/forms/client';
import { Modal } from '@/components/lib/modal';
import { formTemplates } from '@/components/apps/forms/templates';
import { useTranslation } from 'react-i18next';

export type TemplateGalleryProps = {
	open: boolean;
	setOpen: (open: boolean) => void;
	workspaceId: string;
};

export function TemplateGallery({ open, setOpen, workspaceId }: TemplateGalleryProps) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const { mutate, isPending } = useCreateFormMutation(workspaceId, {
		onSuccess: (data) => {
			setOpen(false);
			navigate({ href: `/app/${workspaceId}/forms/${data.data}/designer` });
		},
	});

	return (
		<Modal open={open} setOpen={setOpen} title={t('Start from a template')}>
			<div className='@vsm:grid-cols-2 @vmd:grid-cols-3 grid max-h-[70vh] grid-cols-1 gap-3 overflow-y-auto p-4'>
				{formTemplates.map((template) => (
					<button
						key={template.name}
						type='button'
						disabled={isPending}
						onClick={() =>
							mutate({
								title: template.name,
								description: template.description,
								form_body: template.body,
								submit_text: 'Submit',
								cancel_text: 'Cancel',
								active: true,
								allow_anonymous_responses: true,
								allow_multiple_responses: true,
							})
						}
						className='hover:border-primary focus-visible:outline-primary flex flex-col gap-1 rounded-md border-2 border-gray-100 p-3 text-start shadow-xs focus-visible:outline focus-visible:outline-2 disabled:cursor-not-allowed disabled:opacity-60'
					>
						<span className='font-semibold text-gray-900'>{t(template.name)}</span>
						<span className='text-sm text-gray-500'>{t(template.description)}</span>
						<span className='text-disabled text-xs'>{t('{{count}} fields', { count: template.body.length })}</span>
					</button>
				))}
			</div>
		</Modal>
	);
}
