import { cn } from '@/utils/helpers';
import { ReactNode } from 'react';

export type EmptyStateProps = {
	title: string;
	description?: string;
	action?: ReactNode;
	className?: string;
};

// one layout for every "nothing here" state, with per-entity copy and an optional CTA
export function EmptyState(props: EmptyStateProps) {
	return (
		<div className={cn('flex h-60 w-full flex-col items-center justify-center gap-4 rounded-md border-2 border-gray-200', props.className)}>
			<div className='text-center'>
				<h3 className='text-base font-semibold text-gray-800'>{props.title}</h3>
				{props.description ? <p className='text-sm text-gray-500'>{props.description}</p> : null}
			</div>
			{props.action}
		</div>
	);
}
