'use client';

import ArrowRightIcon from '@heroicons/react/24/outline/ArrowRightIcon';
import Link from '@/compat/link';
import { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

export type NotFoundProps = {
	title?: string;
	code?: number;
	description?: string;
	hideExtras?: boolean;
	hideCode?: boolean;
	homeHref?: string;
	customExtras?: ReactNode;
};

export function NotFound({ ...props }: NotFoundProps) {
	const { t } = useTranslation();
	return (
		<main className='@vsm:py-24 @vlg:px-8 grid min-h-full place-items-center bg-white px-6 py-16'>
			<div className='text-center'>
				{!props.hideCode ? <p className='text-primary text-base font-semibold'>{props.code || '404'}</p> : null}
				<h1 className='@vsm:text-4xl mt-3 text-2xl font-bold tracking-tight text-gray-900'>{t(props.title || 'Page not found')}</h1>
				<p className='mt-6 text-base leading-7 text-gray-600'>{t(props.description || 'Sorry, we couldn’t find the page you’re looking for')}</p>

				{!props.hideExtras ? (
					<div className='mt-10 flex items-center justify-center gap-x-6'>
						<Link
							href={props.homeHref ?? '/'}
							className='bg-primary hover:bg-primaryDark focus-visible:outline-primary rounded-md px-3.5 py-2.5 text-sm font-semibold text-white shadow-xs focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2'
						>
							{t('Go back home')}
						</Link>

						<Link href='/support' className='flex items-center justify-center gap-2 text-sm leading-6 font-semibold'>
							<span>{t('Contact support')}</span>
							<ArrowRightIcon className='h-4 animate-pulse' />
						</Link>
					</div>
				) : null}

				{props.customExtras}
			</div>
		</main>
	);
}

export function PageNotFound(props: NotFoundProps) {
	return (
		<div className='flex h-full min-h-96 items-center justify-center'>
			<NotFound {...props} />
		</div>
	);
}

export function UnAuthorized(props: NotFoundProps) {
	return <NotFound code={401} title='Unauthorized' {...props} />;
}

export function UnAuthorizedPage(props: NotFoundProps) {
	return (
		<div className='flex h-full min-h-96 items-center justify-center'>
			<UnAuthorized description='Sorry, you are not authorized to view this page' homeHref='/app' {...props} />
		</div>
	);
}

export function ComingSoon(props: NotFoundProps) {
	return (
		<div className='flex h-full min-h-96 items-center justify-center'>
			<NotFound description='Coming soon' hideExtras hideCode {...props} />
		</div>
	);
}

export function WorkspaceNotFound(props: NotFoundProps) {
	return (
		<div className='flex h-full min-h-96 items-center justify-center'>
			<NotFound title='Workspace not found' description='Sorry, we couldn’t find the page you’re looking for' homeHref='/app' {...props} />
		</div>
	);
}
