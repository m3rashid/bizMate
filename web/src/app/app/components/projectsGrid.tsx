'use client';

import { App, apps, sideApp } from '@/components/home/appsList';
import { MasonryGrid } from '@/components/lib/masonry';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ, workspaceKey } from '@/utils/constants';
import Link from '@/compat/link';
import { useTranslation } from 'react-i18next';

export function SingleApp(props: { app: App; workspaceId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();

	return (
		<div className='hover:ring-primary flex flex-col items-center justify-center rounded-lg p-3 py-4 shadow-xs ring-1 ring-gray-100 select-none'>
			<h3 className='mt-1 text-base font-semibold'>{t(props.app.name)}</h3>
			<p className='text-disabled mt-1 text-center text-sm'>{t(props.app.description)}</p>

			<div className='mt-3 w-full'>
				{props.app.routes.map((route) => {
					if (!route.objectType || (route.objectType && hasPermission(route.objectType, PERMISSION_READ))) {
						return (
							<Link
								key={route.link}
								href={route.link.replace(workspaceKey, props.workspaceId)}
								className='group hover:bg-primaryLight mt-1 flex cursor-pointer items-center gap-2 rounded-md px-2 py-1 hover:shadow-md'
							>
								<route.icon className='bg-skeletonLight h-7 w-7 rounded-md p-1 shadow-md group-hover:bg-white' />
								<div className='flex flex-col gap-1'>
									<h4 className='mt-1 -mb-1 py-0 text-sm font-semibold'>{t(route.name)}</h4>
									<div className='text-disabled -mt-1 text-xs group-hover:text-gray-500'>{t(route.description)}</div>
								</div>
							</Link>
						);
					}
				})}
			</div>
		</div>
	);
}

export function ProjectsGrid(props: { workspaceId: string }) {
	const { t } = useTranslation();
	return (
		<div className='py-2'>
			<h2 className='ms-0.5 mb-4 text-lg font-semibold'>{t('Apps and Services')}</h2>

			<MasonryGrid columnsCountBreakPoints={{ 350: 1, 750: 2, 900: 3 }} gutter='1rem'>
				{[...apps, sideApp].map((app) => (
					<SingleApp key={app.name} app={app} workspaceId={props.workspaceId} />
				))}
			</MasonryGrid>
		</div>
	);
}
