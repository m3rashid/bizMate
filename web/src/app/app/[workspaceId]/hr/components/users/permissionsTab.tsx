'use client';

import { useAddBarePermissionToUserMutation, useGetUserBarePermissions, useRemovePermissionToUserMutation } from '@/api/permissions/client';
import { Button } from '@/components/lib/button';
import { EmptyState } from '@/components/lib/emptyState';
import { Input } from '@/components/lib/input';
import { PingLoader } from '@/components/lib/loaders';
import { SimpleTable, SimpleTableColumn } from '@/components/lib/simpleTable';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { usePermission } from '@/hooks/permission';
import {
	nilUuid,
	PERMISSION_CREATE,
	PERMISSION_DELETE,
	permissionLevelLabels,
	permissionLevelStringToNumberMap,
	permissionObjectTypes,
} from '@/utils/constants';
import { isUuid } from '@/utils/helpers';
import { RolePermission } from '@/utils/types';
import { FormEvent } from 'react';
import { toast } from 'sonner';
import { useTranslation } from 'react-i18next';

export function UserBarePermissions(props: { userId: string; workspaceId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const { data } = useGetUserBarePermissions(props.workspaceId, props.userId);
	const { mutate: addBarePermissionToUser } = useAddBarePermissionToUserMutation(props.workspaceId, props.userId);
	const { mutate: removeBarePermissionFromUser } = useRemovePermissionToUserMutation(props.workspaceId, props.userId);

	if (!data) {
		return (
			<div className='flex h-40 items-center justify-center'>
				<PingLoader className='h-12 w-12 border-8' />
			</div>
		);
	}

	function hanldeRevokePermission(permission: RolePermission) {
		if (!hasPermission('permission', PERMISSION_DELETE)) {
			toast.error(t('You do not have permission to revoke this permission'));
			return;
		}

		removeBarePermissionFromUser({
			level: permission.level as any,
			object_type: permission.object_type as any,
			...(permission.object_id && permission.object_id !== nilUuid ? { object_id: permission.object_id } : {}),
		});
	}

	function handleAddBarePermission(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();

		if (!hasPermission('permission', PERMISSION_CREATE)) {
			toast.error(t('You do not have permission to assign new permission'));
			return;
		}

		const formData = Object.fromEntries(new FormData(e.target as HTMLFormElement).entries()) as any;
		if (!formData.object_type || !formData.level) {
			toast.error(t('Please fill all required fields'));
			return;
		}

		addBarePermissionToUser({
			level: (permissionLevelStringToNumberMap as any)[formData.level],
			object_type: formData.object_type,
			...(formData.object_id && isUuid(formData.object_id) && formData.object_id !== nilUuid ? { object_id: formData.object_id } : {}),
		});
	}

	const tableColumns: SimpleTableColumn<any>[] = [
		{ dataKey: 'object_type', title: t('Object Type') },
		{
			dataKey: 'level',
			title: t('Status'),
			render: ({ row }) => (
				<p>
					{permissionLevelLabels(row.level)
						.map((label) => t(label))
						.join(', ') || t('none')}
				</p>
			),
		},
		{
			dataKey: 'object_id',
			title: t('Object ID'),
			render: ({ row }) => <p>{row.object_id === nilUuid ? t('N/A') : row.object_id}</p>,
		},
		{
			dataKey: 'id',
			title: '',
			render: ({ row }) => (
				<div className='flex items-center gap-4'>
					<Button size='small' disabled={row.object_type === 'workspace' && row.level === 64} onClick={() => hanldeRevokePermission(row)}>
						{t('Revoke')}
					</Button>
				</div>
			),
		},
	];

	return (
		<>
			<h2 className='px-4 font-semibold'>{t('Assign new permission')}</h2>
			<form
				className='@vsm:flex-row @vsm:items-end @vsm:justify-end flex h-full w-full flex-col items-stretch justify-center gap-4 p-4 pt-2'
				onSubmit={handleAddBarePermission}
			>
				<SingleSelectInput
					required
					name='object_type'
					label={t('Object Type')}
					className='grow'
					options={permissionObjectTypes.map((value) => ({ label: t(value), value }))}
					default={permissionObjectTypes[0]}
				/>

				<SingleSelectInput
					required
					name='level'
					label={t('Permission Level')}
					className='max-w-40 grow'
					options={Object.keys(permissionLevelStringToNumberMap).map((value) => ({ label: t(value), value }))}
					default={Object.keys(permissionLevelStringToNumberMap)[0]}
				/>

				<Input name='object_id' label={t('Object ID')} rootClassName='max-w-48' />

				<Button className='max-w-32 grow' size='small' type='submit'>
					{t('Save')}
				</Button>
			</form>

			<h2 className='mt-4 mb-2 px-4 font-semibold'>{t('Existing bare permissions')}</h2>
			<SimpleTable<any>
				columns={tableColumns}
				data={data.data || []}
				emptyState={<EmptyState title={t('No existing bare permissions found')} className='h-full border-0' />}
			/>
		</>
	);
}
