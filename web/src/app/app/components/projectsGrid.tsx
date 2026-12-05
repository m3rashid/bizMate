'use client';

import { App, apps, sideApp } from '@/components/home/appsList';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ, workspaceKey } from '@/utils/constants';
import Link from 'next/link';
import Masonry, { ResponsiveMasonry } from 'react-responsive-masonry';
import { useTranslation } from 'react-i18next';

export function SingleApp(props: { app: App; workspaceId: string }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();

	return (
		<div className='flex select-none flex-col items-center justify-center rounded-lg p-4 py-6 shadow-lg ring-2 ring-gray-100 hover:ring-primary'>
			<h3 className='mt-2 text-lg font-semibold'>{t(props.app.name)}</h3>
			<p className='mt-1 text-center text-sm text-disabled'>{t(props.app.description)}</p>

			<div className='mt-6 w-full'>
				{props.app.routes.map((route) => {
					if (!route.objectType || (route.objectType && hasPermission(route.objectType, PERMISSION_READ))) {
						return (
							<Link
								key={route.link}
								href={route.link.replace(workspaceKey, props.workspaceId)}
								className='group mt-2 flex cursor-pointer items-center gap-2 rounded-md px-2 py-1 hover:bg-primaryLight hover:shadow-md'
							>
								<route.icon className='h-8 w-8 rounded-md bg-skeletonLight p-1.5 shadow-md group-hover:bg-white' />
								<div className='flex flex-col gap-1.5'>
									<h4 className='-mb-1 mt-1 py-0 text-sm font-semibold'>{t(route.name)}</h4>
									<div className='-mt-1 text-xs text-disabled group-hover:text-gray-500'>{t(route.description)}</div>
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
		<div className='mx-auto max-w-7xl px-6 py-2 lg:px-8'>
			<h2 className='mb-4 ml-0.5 text-lg font-semibold'>{t('Apps and Services')}</h2>

			<ResponsiveMasonry columnsCountBreakPoints={{ 350: 1, 750: 2, 900: 3 }}>
				<Masonry gutter='1rem'>
					{[...apps, sideApp].map((app) => (
						<SingleApp key={app.name} app={app} workspaceId={props.workspaceId} />
					))}
				</Masonry>
			</ResponsiveMasonry>
		</div>
	);
}
