import { cn } from '@/utils/helpers';
import { PropsWithChildren, ReactNode } from 'react';

// One modal footer convention: the primary action is last at the bottom-right,
// the secondary action sits immediately left of it, and Reset/destructive
// actions stay at the far left.
export function ModalFooter(props: PropsWithChildren<{ left?: ReactNode; className?: string }>) {
	return (
		<div className={cn('flex items-center justify-between gap-2 pt-2', props.className)}>
			<div>{props.left}</div>
			<div className='ml-auto flex items-center gap-2'>{props.children}</div>
		</div>
	);
}
