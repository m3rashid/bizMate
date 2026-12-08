'use client';

import { FormCard } from './card';
import AddEditForm from './editForm';
import { queryKeys } from '@/api/queryKeys';
import { Button } from '@/components/lib/button';
import { CardList } from '@/components/lib/cardList';
import { Form } from '@/utils/types';
import PlusIcon from '@heroicons/react/24/outline/PlusIcon';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

export function ListForms(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const [open, setOpen] = useState(false);
	const [editRow, setEditRow] = useState<Form | undefined>(undefined);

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

			<CardList<Form>
				title={t('Forms')}
				paginateUrl={`/${props.workspaceId}/forms/all`}
				queryKeys={[queryKeys.forms]}
				workspaceId={props.workspaceId}
				defaultEmptyStateName='forms'
				otherActions={
					<Button size='small' onClick={() => setOpen(true)} LeftIcon={<PlusIcon className='h-4 w-4' />}>
						{t('New Form')}
					</Button>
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
