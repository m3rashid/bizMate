import { cn } from '@/utils/helpers';
import { Dialog, DialogPanel, DialogTitle, Transition, TransitionChild } from '@headlessui/react';
import XMarkIcon from '@heroicons/react/20/solid/XMarkIcon';
import { Fragment, PropsWithChildren, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { IconButton } from '@/components/lib/iconButton';

export type ModalProps = PropsWithChildren & {
	open: boolean;
	title?: ReactNode;
	setOpen: (val: boolean) => void;
	className?: string;
	titleClassName?: string;
};

// Container rule: short create/edit forms open in a Modal, read-only or short record details in a right Drawer, and complex editors with their own data (projects, roles) stay full pages.
export function Modal(props: ModalProps) {
	const { t } = useTranslation();
	return (
		<Transition show={props.open} as={Fragment}>
			<Dialog onClose={props.setOpen} className='relative z-10'>
				<TransitionChild
					as={Fragment}
					enter='ease-out duration-200'
					enterFrom='opacity-0'
					enterTo='opacity-100'
					leave='ease-in duration-150'
					leaveFrom='opacity-100'
					leaveTo='opacity-0'
				>
					<div className='fixed inset-0 bg-gray-500/75 transition-opacity' />
				</TransitionChild>

				<div className='fixed inset-0 z-10 w-screen overflow-y-auto'>
					<div className='@vsm:items-center @vsm:p-0 flex min-h-full items-center justify-center p-4 text-center'>
						<TransitionChild
							as={Fragment}
							enter='ease-out duration-200'
							enterFrom='opacity-0 translate-y-4 @vsm:translate-y-0 scale-95'
							enterTo='opacity-100 translate-y-0 scale-100'
							leave='ease-in duration-150'
							leaveFrom='opacity-100 translate-y-0 scale-100'
							leaveTo='opacity-0 translate-y-4 @vsm:translate-y-0 scale-95'
						>
							<DialogPanel
								className={cn(
									'relative w-full transform rounded-lg bg-white text-start shadow-md transition-all @vsm:my-8 @vsm:max-w-xl @vmd:max-w-3xl',
									props.className
								)}
							>
								{props.title ? (
									<div className='border-borderColor flex w-full items-center justify-between gap-4 border-b p-3'>
										<DialogTitle as='h3' className={cn('text-base font-semibold leading-6 text-gray-900', props.titleClassName)}>
											{props.title}
										</DialogTitle>
										<IconButton label={t('Close')} onClick={() => props.setOpen(false)} icon={<XMarkIcon className='h-6 w-6' />} />
									</div>
								) : null}
								{props.children}
							</DialogPanel>
						</TransitionChild>
					</div>
				</div>
			</Dialog>
		</Transition>
	);
}
