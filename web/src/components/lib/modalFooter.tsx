import { cn } from '@/utils/helpers';
import { PropsWithChildren, ReactNode } from 'react';

// one footer convention: primary last at bottom-right, secondary immediately left of it, Reset/destructive at far left
export function ModalFooter(props: PropsWithChildren<{ left?: ReactNode; className?: string }>) {
	return (
		<div className={cn('flex items-center justify-between gap-2 pt-2', props.className)}>
			<div>{props.left}</div>
			<div className='ms-auto flex items-center gap-2'>{props.children}</div>
		</div>
	);
}
