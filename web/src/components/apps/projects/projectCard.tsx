'use client';

import { useDeleteProjectMutation } from '@/api/projects/client';
import { CardActions } from '@/components/lib/cardActions';
import { Chip } from '@/components/lib/chip';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_DELETE, PERMISSION_UPDATE } from '@/utils/constants';
import { Project } from '@/utils/types';
import { useFormatDateTime } from '@/hooks/dateLocale';
import PencilSquareIcon from '@heroicons/react/24/outline/PencilSquareIcon';
import TrashIcon from '@heroicons/react/24/outline/TrashIcon';
import Link from '@/compat/link';
import { useTranslation } from 'react-i18next';

export const projectStatusVariants: Record<string, 'primary' | 'success' | 'disabled' | 'secondary'> = {
	active: 'primary',
	paused: 'secondary',
	completed: 'success',
	archived: 'disabled',
};

export function ProjectCard(props: Project & { workspaceId: string; onEdit: () => void }) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const { hasPermission } = usePermission();
	const { mutate: deleteProject } = useDeleteProjectMutation(props.workspaceId);
	const actions = [
		...(hasPermission('project', PERMISSION_UPDATE)
			? [{ label: t('Edit project'), icon: <PencilSquareIcon className='h-8 w-8 p-1.5' />, onClick: props.onEdit }]
			: []),
		...(hasPermission('project', PERMISSION_DELETE)
			? [
					{
						label: t('Delete project'),
						icon: <TrashIcon className='h-8 w-8 p-1.5' />,
						danger: true,
						onClick: () => deleteProject(props.id),
						confirm: {
							title: t('Are you sure?'),
							description: t('Are you sure you want to delete this project? Tasks in it are kept without a project.'),
						},
					},
				]
			: []),
	];

	return (
		<div className='hover:ring-primary relative h-min rounded-lg p-2.5 shadow-xs ring-1 ring-gray-100 select-none'>
			<CardActions actions={actions} />
			<div className='flex flex-wrap items-center gap-2'>
				<Link href={`/app/${props.workspaceId}/projects/${props.id}`} className='font-semibold underline'>
					{props.name}
				</Link>
				<Chip size='small' variant={projectStatusVariants[props.status] || 'primary'}>
					{t(props.status)}
				</Chip>
			</div>

			{props.description ? <p className='text-disabled mt-1 line-clamp-2 text-sm'>{props.description}</p> : null}

			<div className='mt-3'>
				<div className='text-disabled flex items-center justify-between text-xs'>
					<span>{t('Progress')}</span>
					<span>{`${props.progress?.done || 0}/${props.progress?.total || 0} · ${props.progress?.percent || 0}%`}</span>
				</div>
				<div className='bg-skeletonLight mt-1 h-2 w-full overflow-hidden rounded-full'>
					<div className='bg-primary h-full rounded-full' style={{ width: `${props.progress?.percent || 0}%` }} />
				</div>
			</div>

			{props.target_date ? <div className='text-disabled mt-2 text-xs'>{`${t('Target date')}: ${formatDateTime(props.target_date)}`}</div> : null}
		</div>
	);
}
