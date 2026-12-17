'use client';

import { Button } from './button';
import { Modal } from './modal';
import { ModalFooter } from './modalFooter';
import { cloneElement, PropsWithChildren, useState } from 'react';
import { useTranslation } from 'react-i18next';

export type AlertDialogProps = PropsWithChildren<{
	title: string;
	description: string;
	confirmAction: () => void;
	cancelAction?: () => void;
	confirmLabel?: string;
	cancelLabel?: string;
}>;

export function AlertDialog(props: AlertDialogProps) {
	const { t } = useTranslation();
	const [open, setOpen] = useState(false);

	function onConfirm() {
		props.confirmAction();
		setOpen(false);
	}

	function onCancel() {
		if (props.cancelAction) props.cancelAction();
		setOpen(false);
	}

	return (
		<>
			<Modal title={props.title} {...{ open, setOpen }} className='@vsm:max-w-sm @vmd:max-w-md max-w-xs'>
				<div className='@vsm:p-4 p-2'>
					<div>{props.description}</div>

					<ModalFooter className='mt-8'>
						<Button size='small' variant='simple' onClick={onCancel}>
							{props.cancelLabel || t('Cancel')}
						</Button>

						<Button size='small' variant='danger' onClick={onConfirm}>
							{props.confirmLabel || t('Confirm')}
						</Button>
					</ModalFooter>
				</div>
			</Modal>

			{cloneElement(props.children as any, { onClick: () => setOpen(true) })}
		</>
	);
}
