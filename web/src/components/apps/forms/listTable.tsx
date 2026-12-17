'use client';

import { FormCard } from './card';
import AddEditForm from './editForm';
import { TemplateGallery } from './templateGallery';
import { queryKeys } from '@/api/queryKeys';
import { Button } from '@/components/lib/button';
import { CardList } from '@/components/lib/cardList';
import { Input } from '@/components/lib/input';
import { PillButton, PillGroup } from '@/components/lib/tabs';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_CREATE, PERMISSION_EXPORT } from '@/utils/constants';
import { Form } from '@/utils/types';
import PlusIcon from '@heroicons/react/24/outline/PlusIcon';
import Squares2X2Icon from '@heroicons/react/24/outline/Squares2X2Icon';
import { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';

export function ListForms(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const [open, setOpen] = useState(false);
	const [templatesOpen, setTemplatesOpen] = useState(false);
	const [editRow, setEditRow] = useState<Form | undefined>(undefined);
	const [searchInput, setSearchInput] = useState('');
	const [search, setSearch] = useState('');
	const [active, setActive] = useState('');
	const canCreate = hasPermission('form', PERMISSION_CREATE);
	const canExport = hasPermission('form', PERMISSION_EXPORT);

	// typing must not fire a request per keystroke
	useEffect(() => {
		const timer = setTimeout(() => setSearch(searchInput.trim()), 300);
		return () => clearTimeout(timer);
	}, [searchInput]);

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

			<div className='mb-3 flex flex-wrap items-center gap-2'>
				<div className='@vsm:w-64 w-full'>
					<Input name='search' placeholder={t('Search forms')} value={searchInput} onChange={(e) => setSearchInput(e.target.value)} />
				</div>
				<PillGroup>
					{[
						{ label: t('All'), value: '' },
						{ label: t('Active'), value: 'true' },
						{ label: t('Inactive'), value: 'false' },
					].map((option) => (
						<PillButton key={option.value} active={active === option.value} onClick={() => setActive(option.value)}>
							{option.label}
						</PillButton>
					))}
				</PillGroup>
			</div>

			<CardList<Form>
				title={t('Forms')}
				paginateUrl={`/${props.workspaceId}/forms/all`}
				queryKeys={[queryKeys.forms]}
				queryParams={{ search: search || undefined, active: active || undefined }}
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
				tableExportprops={canExport ? { tableName: 'forms_table', mutationKeys: [], workspaceId: props.workspaceId } : undefined}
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
