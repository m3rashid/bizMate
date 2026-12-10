'use client';

import { UserDetails } from './detailsTab';
import { UserBarePermissions } from './permissionsTab';
import { UserRoles } from './rolesTab';
import { Drawer } from '@/components/lib/drawer';
import { Tab, Tabs } from '@/components/lib/tabs';
import { User } from '@/utils/types';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';

type UserDetailDrawerProps = User & {
	open: boolean;
	workspaceId: string;
	onClose: () => void;
};

export function UserDetailDrawer({ open, onClose, workspaceId, ...user }: UserDetailDrawerProps) {
	const { t } = useTranslation();
	const [selectedTab, setSelectedTab] = useState('details');
	const tabs: Tab<any>[] = useMemo(
		() => [
			{
				id: 'details',
				label: t('Member Details'),
				Component: UserDetails,
				componentProps: { workspaceId, user },
			},
			{
				id: 'roles',
				label: t('Roles'),
				Component: UserRoles,
				componentProps: { workspaceId, userId: user.id },
			},
			{
				id: 'permissions',
				label: t('Bare Permissions'),
				Component: UserBarePermissions,
				componentProps: { workspaceId, userId: user.id },
			},
		],
		// eslint-disable-next-line react-hooks/exhaustive-deps
		[t, user.id, workspaceId]
	);

	return (
		<Drawer open={open} setOpen={onClose} from='right' title={t('Member Details')}>
			<Tabs tabClassName='p-2 pt-4 pl-4' tabs={tabs} {...{ selectedTab, setSelectedTab }} />
		</Drawer>
	);
}
