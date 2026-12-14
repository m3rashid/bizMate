import { FormElementType } from '@/components/apps/forms/renderer/types';
import { Tooltip } from '@/components/lib/tooltip';
import { useFormDesigner } from '@/hooks/formDesigner';
import { cn } from '@/utils/helpers';
import { useSortable } from '@dnd-kit/sortable';
import { CSS } from '@dnd-kit/utilities';
import DocumentDuplicateIcon from '@heroicons/react/24/outline/DocumentDuplicateIcon';
import XMarkIcon from '@heroicons/react/20/solid/XMarkIcon';
import { PropsWithChildren } from 'react';
import { useTranslation } from 'react-i18next';

export type ElementWrapperProps = PropsWithChildren & {
	item: FormElementType;
};

export function ElementWrapper(props: ElementWrapperProps) {
	const { t } = useTranslation();
	const { removeNode, duplicateNode, setFormDesigner, selectedNode } = useFormDesigner();
	const { attributes, setNodeRef, listeners, transform, transition, isDragging } = useSortable({ id: props.item.id });

	return (
		<div
			ref={setNodeRef}
			{...attributes}
			{...listeners}
			className={cn(
				'group relative my-1.5 rounded-md border border-gray-200 px-2.5 py-1.5',
				selectedNode?.id === props.item.id ? 'ring-2 ring-danger' : 'bg-gray-100',
				isDragging ? 'cursor-grab' : ''
			)}
			onClick={() => setFormDesigner((prev) => ({ ...prev, selectedNode: props.item }))}
			style={{ transition, transform: CSS.Transform.toString(transform), viewTransitionName: `form-wrapper-${props.item.id}` }}
		>
			{props.children}
			<div
				className={cn(
					'absolute -right-3 -top-3 z-10 flex gap-1 transition-opacity',
					selectedNode?.id === props.item.id ? 'opacity-100' : 'pointer-events-none opacity-0',
					'group-hover:pointer-events-auto group-hover:opacity-100 focus-within:pointer-events-auto focus-within:opacity-100'
				)}
			>
				<Tooltip position='right' label={t('Duplicate element')}>
					<button
						type='button'
						aria-label={t('Duplicate element')}
						className='border-borderColor hover:bg-primary rounded-full border bg-white p-1 hover:border-0 hover:text-white'
						onPointerDown={(e) => e.stopPropagation()}
						onClick={(e) => {
							e.stopPropagation();
							e.preventDefault();
							duplicateNode(props.item.id);
						}}
					>
						<DocumentDuplicateIcon className='-mr-0.5 h-5 w-5' />
					</button>
				</Tooltip>

				<Tooltip position='right' label={t('Remove element')}>
					<button
						type='button'
						aria-label={t('Remove element')}
						className='border-borderColor hover:bg-danger rounded-full border bg-white p-1 hover:border-0 hover:text-white'
						onPointerDown={(e) => e.stopPropagation()}
						onClick={(e) => {
							e.stopPropagation();
							e.preventDefault();
							removeNode(props.item.id);
						}}
					>
						<XMarkIcon className='-mr-0.5 h-5 w-5' />
					</button>
				</Tooltip>
			</div>
		</div>
	);
}
