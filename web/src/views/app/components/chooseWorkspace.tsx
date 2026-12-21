import { useNavigate } from '@tanstack/react-router';

import { useCreateWorkspaceMutation } from '@/api/workspaces/client';
import { Button } from '@/components/lib/button';
import { ColorInput } from '@/components/lib/colorInput';
import { Input } from '@/components/lib/input';
import { Modal } from '@/components/lib/modal';
import { ModalFooter } from '@/components/lib/modalFooter';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { isUuid } from '@/utils/helpers';
import { Workspace } from '@/utils/types';
import PlusIcon from '@heroicons/react/24/outline/PlusIcon';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';

function WorkspaceCardBg(props: { color: string }) {
	if (!props.color || !props.color.startsWith('#')) return null;
	return (
		<svg width='100%' height='100%' viewBox='0 0 400 400' className='absolute rounded-lg'>
			<rect fill='#fff' width='400' height='400' />
			<g fillOpacity='1'>
				<circle fill={props.color} opacity={0.1} cx='0' cy='400' r='400' />
				<circle fill={props.color} opacity={0.2} cx='0' cy='400' r='300' />
				<circle fill={props.color} opacity={0.3} cx='0' cy='400' r='200' />
				<circle fill={props.color} opacity={0.4} cx='0' cy='400' r='100' />
			</g>
		</svg>
	);
}

export function WorkspaceCard(workspace: Workspace) {
	const navigate = useNavigate();

	function handleSelectWorkspace() {
		if (!isUuid(workspace.id)) return;
		navigate({ href: '/app/' + workspace.id });
	}

	return (
		<button
			type='button'
			onClick={handleSelectWorkspace}
			className='hover:ring-primary focus-visible:outline-primary relative flex h-40 w-40 cursor-pointer items-center justify-center overflow-hidden rounded-lg bg-white p-2.5 text-start shadow-xs ring-1 ring-gray-100 select-none focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2'
		>
			<WorkspaceCardBg color={workspace.color} />
			<h3 className='z-50 text-center font-semibold'>{workspace.name}</h3>
		</button>
	);
}

export function CreateWorkspace() {
	const { t } = useTranslation();
	const [open, setOpen] = useState(false);

	const { mutate: createWorkspace } = useCreateWorkspaceMutation({ onSuccess: () => setOpen(false) });

	function handleSubmit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.target as HTMLFormElement).entries()) as any;
		if (!formData.name || !formData.color) return;
		createWorkspace({ name: formData.name, description: formData.description, color: formData.color });
	}

	return (
		<>
			<button
				type='button'
				onClick={() => setOpen(true)}
				className='group hover:ring-primary focus-visible:outline-primary flex h-40 w-40 cursor-pointer items-center justify-center rounded-lg bg-white p-2.5 shadow-xs ring-1 ring-gray-100 select-none focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2'
			>
				<span className='bg-skeletonLight group-hover:bg-skeletonDark flex flex-col items-center justify-center rounded-lg p-4'>
					<PlusIcon aria-hidden='true' className='text-disabled h-12 w-12 group-hover:text-black' />
					{t('New workspace')}
				</span>
			</button>

			<Modal title={t('New workspace')} open={open} setOpen={() => setOpen(false)} className='@vmd:max-w-xl'>
				<form className='flex flex-col gap-4' onSubmit={handleSubmit}>
					<div className='flex flex-col gap-4 p-4'>
						<Input name='name' type='name' label={t('Name')} placeholder={t('BizMate Hero')} required />
						<ColorInput name='color' label={t('Color')} defaultValue='#f48a8a' required />
						<TextAreaInput name='description' label={t('Description')} />
					</div>

					<ModalFooter className='border-borderColor border-t p-2'>
						<Button size='small' variant='simple' type='button' onClick={() => setOpen(false)}>
							{t('Cancel')}
						</Button>
						<Button size='small' type='submit'>
							{t('Create workspace')}
						</Button>
					</ModalFooter>
				</form>
			</Modal>
		</>
	);
}
