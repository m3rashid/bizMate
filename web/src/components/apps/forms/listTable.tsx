'use client';

import { FormCard } from './card';
import AddEditForm from './editForm';
import { TemplateGallery } from './templateGallery';
import { queryKeys } from '@/api/queryKeys';
import { Button } from '@/components/lib/button';
import { CardList } from '@/components/lib/cardList';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_CREATE } from '@/utils/constants';
import { Form } from '@/utils/types';
import PlusIcon from '@heroicons/react/24/outline/PlusIcon';
import Squares2X2Icon from '@heroicons/react/24/outline/Squares2X2Icon';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

export function ListForms(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const [open, setOpen] = useState(false);
	const [templatesOpen, setTemplatesOpen] = useState(false);
	const [editRow, setEditRow] = useState<Form | undefined>(undefined);
	const canCreate = hasPermission('form', PERMISSION_CREATE);

	return (
		<>
			<AddEditForm
				open={open}
				workspaceId={props.workspaceId}
				form={editRow}
				onClose={() => {
					setOpen(false);
					setEditRow(undefined);
				}}
			/>

			<TemplateGallery open={templatesOpen} setOpen={setTemplatesOpen} workspaceId={props.workspaceId} />

			<CardList<Form>
				title={t('Forms')}
				paginateUrl={`/${props.workspaceId}/forms/all`}
				queryKeys={[queryKeys.forms]}
				workspaceId={props.workspaceId}
				defaultEmptyStateName='forms'
				otherActions={
					canCreate ? (
						<div className='flex items-center gap-2'>
							<Button size='small' variant='simple' onClick={() => setTemplatesOpen(true)} LeftIcon={<Squares2X2Icon className='h-4 w-4' />}>
								{t('Templates')}
							</Button>
							<Button size='small' onClick={() => setOpen(true)} LeftIcon={<PlusIcon className='h-4 w-4' />}>
								{t('New form')}
							</Button>
						</div>
					) : undefined
				}
				description={t('Create and manage all forms')}
				tableExportprops={{ tableName: 'forms_table', mutationKeys: [], workspaceId: props.workspaceId }}
				cardRenderer={(form) => (
					<FormCard
						workspaceId={props.workspaceId}
						{...{
							...form,
							onEdit: () => {
								setEditRow(form);
								setOpen(true);
							},
						}}
					/>
				)}
			/>
		</>
	);
}
