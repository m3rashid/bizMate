'use client';

import { App } from '@/components/home/appsList';
import { Tooltip } from '@/components/lib/tooltip';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ, workspaceKey } from '@/utils/constants';
import InformationCircleIcon from '@heroicons/react/24/outline/InformationCircleIcon';
import { Link } from 'next-view-transitions';
import { useTranslation } from 'react-i18next';

export function RenderApp(props: { app: App; workspaceId: string; closeDrawer: () => void }) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();

	const overallPermitted = props.app.routes.some(
		(route) => !route.objectType || (route.objectType && hasPermission(route.objectType, PERMISSION_READ))
	);

	if (!overallPermitted) return null;
	return (
		<div className='h-min select-none'>
			<div className='flex items-center gap-2'>
				<h3 className='text-sm font-semibold text-disabled'>{t(props.app.name)}</h3>
				<Tooltip label={t(props.app.description)} position='right'>
					<InformationCircleIcon className='h-4 w-4 text-disabled' />
				</Tooltip>
			</div>

			<div className='mt-1.5 flex flex-col gap-2'>
				{props.app.routes.map((route) => {
					if (!route.hideInSidebar && (!route.objectType || (route.objectType && hasPermission(route.objectType, PERMISSION_READ)))) {
						return (
							<Link
								key={route.link}
								onClick={props.closeDrawer}
								href={route.link.replace(workspaceKey, props.workspaceId)}
								className='group flex cursor-pointer items-center gap-2 rounded-md px-2 py-0.5 hover:bg-primaryLight hover:shadow-md'
							>
								<route.icon className='h-7 w-7 rounded-md bg-skeletonLight p-1.5 shadow-md group-hover:bg-white' />

								<div className='flex flex-col gap-1.5'>
									<h4 className='-mb-1 mt-1 py-0 text-sm font-semibold'>{t(route.name)}</h4>
									<div className='-mt-1 text-xs text-disabled'>{t(route.description)}</div>
								</div>
							</Link>
						);
					}
				})}
			</div>
		</div>
	);
}
