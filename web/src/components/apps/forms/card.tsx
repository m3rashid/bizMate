'use client';

import { useDeleteFormMutation } from '@/api/forms/client';
import { ShareFormModal } from '@/components/apps/forms/shareForm';
import { Chip } from '@/components/lib/chip';
import { CardActions } from '@/components/lib/cardActions';
import { Tooltip } from '@/components/lib/tooltip';
import { IconButton } from '@/components/lib/iconButton';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_DELETE, PERMISSION_UPDATE } from '@/utils/constants';
import { cn } from '@/utils/helpers';
import { Form } from '@/utils/types';
import EyeIcon from '@heroicons/react/20/solid/EyeIcon';
import LockClosedIcon from '@heroicons/react/20/solid/LockClosedIcon';
import ClipboardIcon from '@heroicons/react/24/outline/ClipboardIcon';
import InformationCircleIcon from '@heroicons/react/24/outline/InformationCircleIcon';
import LockOpenIcon from '@heroicons/react/24/outline/LockOpenIcon';
import PencilSquareIcon from '@heroicons/react/24/outline/PencilSquareIcon';
import ShareIcon from '@heroicons/react/24/outline/ShareIcon';
import TrashIcon from '@heroicons/react/24/outline/TrashIcon';
import { useFormatDateTime } from '@/hooks/dateLocale';
import Link from '@/compat/link';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

export function FormCard(props: Form & { onEdit: () => void; workspaceId: string }) {
	const { t } = useTranslation();
	const formatDateTime = useFormatDateTime();
	const { hasPermission } = usePermission();
	const { mutate: deleteForm } = useDeleteFormMutation(props.id, props.workspaceId);
	const [shareOpen, setShareOpen] = useState(false);

	return (
		<div className='hover:ring-primary relative h-min rounded-lg p-2.5 shadow-xs ring-1 ring-gray-100 select-none'>
			<ShareFormModal form={props} workspaceId={props.workspaceId} open={shareOpen} setOpen={setShareOpen} />
			<div className='flex grow items-center gap-2'>
				<Link
					href={`/app/${props.workspaceId}/forms/${props.id}/designer`}
					className={cn('font-semibold underline', props.active ? 'text-success' : 'text-danger')}
				>
					{props.title}
				</Link>
				<Chip size='small' variant={props.active ? 'success' : 'disabled'}>
					{props.active ? t('Active') : t('Inactive')}
				</Chip>
				<Tooltip
					position='right'
					label={
						<div className='flex flex-col'>
							<div className='flex items-center gap-2'>
								<span>{props.active ? t('This form is active') : t('This form is inactive')}</span>
							</div>
							<div className='flex items-center gap-2'>
								{props.allow_anonymous_responses ? <LockOpenIcon className='h-4 w-4' /> : <LockClosedIcon className='h-4 w-4' />}
								<span>{props.allow_anonymous_responses ? t('Accepting anonymous responses') : t('Not accepting anonymous responses')}</span>
							</div>
						</div>
					}
				>
					<InformationCircleIcon className='text-disabled h-5 w-5' />
				</Tooltip>
			</div>

			<div className='text-disabled mb-2 text-xs'>{`${t('Created')}: ${formatDateTime(props.created_at)}`}</div>
			{props.description ? <div className='text-sm'>{props.description}</div> : null}

			<CardActions
				actions={[
					...(hasPermission('form', PERMISSION_UPDATE)
						? [{ label: t('Edit Form'), icon: <PencilSquareIcon className='h-8 w-8 p-1.5' />, onClick: props.onEdit }]
						: []),
					...(hasPermission('form', PERMISSION_DELETE)
						? [
								{
									label: t('Delete Form'),
									icon: <TrashIcon className='h-8 w-8 p-1.5' />,
									danger: true,
									onClick: deleteForm,
									confirm: { title: t('Are you sure?'), description: t('Are you sure you want to delete this form?') },
								},
							]
						: []),
				]}
			/>

			<div className='mt-4 flex w-full flex-wrap gap-2'>
				<Tooltip label={t('Copy Form URL')} position='right'>
					<IconButton
						label={t('Copy Form URL')}
						className='bg-secondary hover:bg-secondary h-7 w-7 rounded-lg p-1.5 text-white hover:text-white'
						onClick={() => {
							navigator.clipboard.writeText(`${window.location.origin}/app/${props.workspaceId}/forms/${props.id}`);
							toast.success(t('Copied Form URL to clipboard'));
						}}
						icon={<ClipboardIcon className='h-4 w-4' />}
					/>
				</Tooltip>

				<Tooltip label={t('Share Form')} position='right'>
					<IconButton
						label={t('Share Form')}
						className='bg-primary hover:bg-primary h-7 w-7 rounded-lg p-1.5 text-white hover:text-white'
						onClick={() => setShareOpen(true)}
						icon={<ShareIcon className='h-4 w-4' />}
					/>
				</Tooltip>

				<Tooltip label={t('Show Form preview')} position='right'>
					<Link aria-label={t('Show Form preview')} href={`/app/${props.workspaceId}/forms/${props.id}/preview`}>
						<Chip>
							<EyeIcon className='h-4 w-4' />
						</Chip>
					</Link>
				</Tooltip>

				<Tooltip label={t('Show form Responses')} position='right'>
					<Link href={`/app/${props.workspaceId}/forms/${props.id}/responses`}>
						<Chip>{t('Responses')}</Chip>
					</Link>
				</Tooltip>

				<Tooltip label={t('Show form Analytics')} position='right'>
					<Link href={`/app/${props.workspaceId}/forms/${props.id}/analytics`}>
						<Chip>{t('Analytics')}</Chip>
					</Link>
				</Tooltip>
			</div>
		</div>
	);
}
