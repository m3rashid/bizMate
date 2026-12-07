'use client';

import { useCreateRoleMutation, useUpdateRoleMutation } from '@/api/permissions/client';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { Modal } from '@/components/lib/modal';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { SimpleTable } from '@/components/lib/simpleTable';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { TextAreaInput } from '@/components/lib/textAreaInput';
import { usePermission } from '@/hooks/permission';
import {
	nilUuid,
	PERMISSION_CREATE,
	PERMISSION_UPDATE,
	permissionLevelNumberToStringMap,
	permissionLevelStringToNumberMap,
	permissionObjectTypes,
} from '@/utils/constants';
import { Role, RolePermission } from '@/utils/types';
import { useRouter } from 'next/navigation';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

type AddEditRoleProps = {
	workspaceId: string;
	role?: Role;
};

export function AddEditRole(props: AddEditRoleProps) {
	const { t } = useTranslation();
	const router = useRouter();
	const { hasPermission } = usePermission();
	const [addEditPermissionModalOpen, setAddEditPermissionModalOpen] = useState(false);
	const [editPermissionRow, setEditPermissionRow] = useState<(RolePermission & { index: number }) | undefined>(undefined);
	const [permissions, setPermissions] = useState(props.role ? props.role.permissions : []);
	const { mutate: createRole } = useCreateRoleMutation(props.workspaceId, {
		onSuccess: () => router.push(`/app/${props.workspaceId}/hr?tab=roles&page=1`),
	});
	const { mutate: updateRole } = useUpdateRoleMutation(props.workspaceId, {
		onSuccess: () => router.push(`/app/${props.workspaceId}/hr?tab=roles&page=1`),
	});

	function handleAddEditRole(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();

		if (!!props.role && !hasPermission('role', PERMISSION_UPDATE)) {
			toast.error(t('You do not have permission to update this role'));
			return;
		} else if (!hasPermission('role', PERMISSION_CREATE)) {
			toast.error(t('You do not have permission to create a role'));
			return;
		}

		const formData = Object.fromEntries(new FormData(e.target as HTMLFormElement).entries()) as any;
		if (!formData.name) {
			toast.error(t('Please fill all required fields'));
			return;
		}

		if (permissions.length === 0) {
			toast.error(t('Please add permissions'));
			return;
		}

		if (!!props.role) {
			updateRole({
				...props.role,
				...formData,
				permissions: permissions.map((perm) => ({ ...perm, object_id: perm.object_id || undefined })),
				workspaceId: props.workspaceId,
				roleId: props.role.id,
			});
		} else {
			createRole({
				...formData,
				permissions: permissions.map((perm) => ({ ...perm, object_id: perm.object_id || undefined })),
				workspaceId: props.workspaceId,
			});
		}
	}

	function addPermission(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.target as HTMLFormElement).entries()) as any;
		if (!formData.object_type || !formData.level) {
			toast.error(t('Please fill all required fields'));
			return;
		}

		const newPermission: RolePermission = {
			...formData,
			level: (permissionLevelStringToNumberMap as any)[formData.level] || 0,
		};

		if (editPermissionRow) {
			const newPermissions = [...permissions];
			newPermissions[editPermissionRow.index] = newPermission;
			setPermissions(newPermissions);
		} else {
			setPermissions([...permissions, newPermission]);
		}

		setEditPermissionRow(undefined);
		setAddEditPermissionModalOpen(false);
	}

	function openAddPermissionModal() {
		setAddEditPermissionModalOpen(true);
	}

	function removePermissionAtIndex(index: number) {
		setPermissions((prev) => prev.filter((_, i) => i !== index));
	}

	if (!hasPermission('role', props.role ? PERMISSION_UPDATE : PERMISSION_CREATE)) return <UnAuthorizedPage />;
	return (
		<>
			<Modal
				open={addEditPermissionModalOpen}
				setOpen={setAddEditPermissionModalOpen}
				title={t(!!editPermissionRow ? 'Edit Permission' : 'Add Permission')}
			>
				<form className='h-full pt-4' onSubmit={addPermission}>
					<div className='flex flex-col gap-4 px-4'>
						<SingleSelectInput
							required
							name='object_type'
							label={t('Object Type')}
							default={editPermissionRow?.object_type}
							options={permissionObjectTypes.map((value) => ({ label: t(value), value }))}
						/>

						{/* TODO: also take objectID into account */}
						{/* <Input name='object_id' label='Object ID' defaultValue={editPermissionRow?.object_id} /> */}

						<SingleSelectInput
							required
							name='level'
							label={t('Permission Level')}
							default={!!editPermissionRow ? t(permissionLevelNumberToStringMap[editPermissionRow.level]) : undefined}
							options={Object.keys(permissionLevelStringToNumberMap).map((value) => ({ label: t(value), value }))}
						/>
					</div>

					<div className='mt-4 flex flex-grow-0 items-center justify-between border-t border-borderColor px-3 py-2'>
						<Button variant='simple' type='reset'>
							{t('Reset')}
						</Button>
						<Button type='submit'>{t('Save')}</Button>
					</div>
				</form>
			</Modal>

			<form onSubmit={handleAddEditRole}>
				<div className='flex flex-grow flex-col gap-8 overflow-y-auto md:flex-row'>
					<div className='max-w-md flex-grow'>
						<Input name='name' required label={t('Name')} defaultValue={props.role?.name} />
						<TextAreaInput name='description' label={t('Description')} defaultValue={props.role?.description} />
					</div>

					<div className='flex-grow'>
						<div className='mb-4 flex items-baseline gap-8'>
							<p>
								{t('Permissions')} <span className='text-danger'>*</span>
							</p>

							{permissions.length > 0 ? (
								<Button type='button' size='small' onClick={openAddPermissionModal}>
									{t('Add Permissions')}
								</Button>
							) : null}
						</div>

						{permissions.length === 0 ? (
							<div className='flex h-80 items-center justify-center rounded-lg border-2 border-dashed border-disabled'>
								<Button type='button' size='small' onClick={openAddPermissionModal}>
									{t('Add Permissions')}
								</Button>
							</div>
						) : null}

						<SimpleTable<any>
							data={permissions}
							columns={[
								{ dataKey: 'object_type', title: t('Object Type') },
								{ dataKey: 'object_id', title: t('Object ID'), render: ({ row }) => (row.object_id === nilUuid ? t('N/A') : row.object_id) },
								{
									dataKey: 'level',
									title: t('Permission Level'),
									render: ({ row }) => t((permissionLevelNumberToStringMap as any)[row.level] || 'unknown'),
								},
								{
									dataKey: 'actions',
									title: t('Actions'),
									render: ({ row, rowIndex }) => (
										<div className='flex gap-2'>
											<Button
												type='button'
												size='small'
												onClick={(e) => {
													e.preventDefault();
													removePermissionAtIndex(rowIndex);
												}}
											>
												{t('Remove')}
											</Button>
											<Button
												type='button'
												size='small'
												onClick={(e) => {
													e.preventDefault();
													setAddEditPermissionModalOpen(true);
													setEditPermissionRow({ ...row, index: rowIndex });
												}}
											>
												{t('Edit')}
											</Button>
										</div>
									),
								},
							]}
						/>
					</div>
				</div>

				<div className='flex flex-grow-0 items-center justify-between border-t border-borderColor px-3 py-2'>
					<Button variant='simple' type='reset'>
						{t('Reset')}
					</Button>
					<Button type='submit'>{t('Save')}</Button>
				</div>
			</form>
		</>
	);
}
