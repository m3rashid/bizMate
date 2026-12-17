import { AlertDialog } from '@/components/lib/alertDialog';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { Modal } from '@/components/lib/modal';
import { useCreateTaskLabelMutation, useDeleteTaskLabelMutation, useGetTaskLabels } from '@/api/tasks/client';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

export function LabelsModal(props: { open: boolean; setOpen: (open: boolean) => void; workspaceId: string }) {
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
