import { cn } from '@/utils/helpers';
import { Popover, PopoverButton, PopoverPanel } from '@headlessui/react';
import ChevronDownIcon from '@heroicons/react/20/solid/ChevronDownIcon';
import { PropsWithChildren, ReactNode } from 'react';

export type PopoverMenuProps = PropsWithChildren<{
	trigger: ReactNode;
	position: 'left' | 'right' | 'center';
	popoverButtonClassName?: string;
	popoverPanelClassName?: string;
}>;

export function PopoverMenu(props: PopoverMenuProps) {
	return (
		<Popover className='relative'>
			<PopoverButton
				className={cn('inline-flex items-center gap-x-1 text-sm font-semibold leading-6 text-gray-900 outline-none', props.popoverButtonClassName)}
			>
				{props.trigger}
				<ChevronDownIcon aria-hidden='true' className='h-5 w-5' />
			</PopoverButton>

			<PopoverPanel
				transition
				anchor={{ to: props.position === 'left' ? 'bottom end' : props.position === 'right' ? 'bottom start' : 'bottom', gap: 6 }}
				// elevation lives on the panel: the anchored panel gets an inline
				// overflow and would clip a shadow painted by a child
				className='z-10 flex rounded-lg bg-white text-sm leading-6 shadow-lg ring-1 ring-primary ring-opacity-25 transition data-[closed]:-translate-y-4 data-[closed]:opacity-0 data-[enter]:duration-200 data-[leave]:duration-150 data-[enter]:ease-out data-[leave]:ease-in'
			>
				<div className={cn('flex-auto overflow-hidden rounded-lg', props.popoverPanelClassName)}>{props.children}</div>
			</PopoverPanel>
		</Popover>
	);
}
