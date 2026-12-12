'use client';

import { RenderApp } from '@/components/home/apps';
import { apps, sideApp } from '@/components/home/appsList';
import { WorkspaceBadge } from '@/components/home/workspaceAccent';
import { Drawer } from '@/components/lib/drawer';
import Squares2X2Icon from '@heroicons/react/24/outline/Squares2X2Icon';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

export function AppDrawer(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const [open, setOpen] = useState(false);
	return (
		<div>
			<button
				type='button'
				onClick={() => setOpen(true)}
				aria-label={t('Open apps and services')}
				className='flex h-10 w-10 cursor-pointer items-center justify-center rounded-md p-2 hover:bg-gray-200 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'
			>
				<Squares2X2Icon aria-hidden='true' className='h-6 w-6' />
			</button>
			<Drawer className='z-[99] max-w-80' from='left' title={t('Apps and Services')} open={open} setOpen={setOpen}>
				<div className='flex flex-col gap-6 p-3'>
					<WorkspaceBadge workspaceId={props.workspaceId} />
					{apps.map((app) => (
						<RenderApp key={app.name} app={app} workspaceId={props.workspaceId} closeDrawer={() => setOpen(false)} />
					))}
					<RenderApp app={sideApp} workspaceId={props.workspaceId} closeDrawer={() => setOpen(false)} />
				</div>
			</Drawer>
		</div>
	);
}
