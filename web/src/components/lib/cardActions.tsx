'use client';

import { AlertDialog } from '@/components/lib/alertDialog';
import { IconButton } from '@/components/lib/iconButton';
import { Tooltip } from '@/components/lib/tooltip';
import { ReactNode } from 'react';

export type CardAction = {
	label: string;
	icon: ReactNode;
	onClick: () => void;
	danger?: boolean;
	confirm?: { title: string; description: string };
};

// one action layout for every entity card: icon buttons in the top-right,
// destructive actions styled as such, with confirmation when given
export function CardActions(props: { actions: CardAction[] }) {
	return (
		<div className='absolute right-1 top-1 flex items-center gap-1'>
			{props.actions.map((action) => {
				const button = (
					<IconButton
						label={action.label}
						onClick={action.onClick}
						icon={action.icon}
						className={action.danger ? 'hover:bg-dangerLight hover:text-danger' : undefined}
					/>
				);
				return (
					<Tooltip key={action.label} label={action.label} position='left'>
						{action.confirm ? (
							<AlertDialog title={action.confirm.title} description={action.confirm.description} confirmAction={action.onClick}>
								{button}
							</AlertDialog>
						) : (
							button
						)}
					</Tooltip>
				);
			})}
		</div>
	);
}
