import { cn } from '@/utils/helpers';
import { ReactNode } from 'react';

export type CardProps = {
	title?: ReactNode;
	description?: ReactNode;
	danger?: boolean;
	disabled?: boolean;
	className?: string;
	children: ReactNode;
};

export function Card(props: CardProps) {
	return (
		<section
			data-disabled={props.disabled}
			className={cn(
				'flex flex-col gap-4 rounded-lg p-4 shadow-lg ring-2',
				props.danger ? 'ring-danger/30' : 'ring-gray-100',
				props.disabled ? 'cursor-not-allowed opacity-60 [&_*]:cursor-not-allowed' : '',
				props.className
			)}
		>
			{props.title || props.description ? (
				<div>
					{props.title ? <h2 className='text-lg font-semibold'>{props.title}</h2> : null}
					{props.description ? <p className='text-sm text-disabled'>{props.description}</p> : null}
				</div>
			) : null}
			{props.children}
		</section>
	);
}
