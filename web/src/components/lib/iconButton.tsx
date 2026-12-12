'use client';

import { cn } from '@/utils/helpers';
import { ButtonHTMLAttributes, ReactNode } from 'react';

export type IconButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
	label: string;
	icon: ReactNode;
};

// IconButton keeps icon-only actions named for screen readers and reachable
// with the keyboard.
export function IconButton({ label, icon, className, ...props }: IconButtonProps) {
	return (
		<button
			type='button'
			aria-label={label}
			title={label}
			{...props}
			className={cn(
				'inline-flex items-center justify-center rounded-md text-disabled transition-colors hover:bg-primaryLight hover:text-gray-700 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
				className
			)}
		>
			{icon}
		</button>
	);
}
