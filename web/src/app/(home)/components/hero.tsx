'use client';

import { HomeBackgroundWithSvg } from '@/components/home/homeBgSvg';
import { BrandLogo } from '@/components/lib/brandLogo';
import ArrowRightIcon from '@heroicons/react/24/outline/ArrowRightIcon';
import Link from '@/compat/link';
import { useTranslation } from 'react-i18next';

export function Hero() {
	const { t } = useTranslation();
	return (
		<HomeBackgroundWithSvg>
			<div className='@vlg:flex @vlg:px-8 mx-auto max-h-[160vh] min-h-[calc(100vh-48px)] max-w-7xl px-6 py-20'>
				<div className='@vlg:mx-0 @vlg:max-w-xl @vlg:pt-8 mx-auto max-w-2xl shrink-0'>
					<BrandLogo className='w-fit' imgClassName='h-20 w-20' />

					<h1 className='@vsm:text-6xl mt-10 text-4xl font-bold tracking-tight'>{t('Manage your organization with confidence')}</h1>
					<p className='mt-6 text-lg leading-8 text-gray-700'>
						{t(
							'Bizmate covers all your business needs, from project management, teams management, forms and surveys, to analytics, reporting and much more'
						)}
					</p>
					<div className='mt-10 flex items-center gap-x-6'>
						<Link
							href='/auth/register'
							className='bg-primary hover:bg-primaryDark focus-visible:outline-primary rounded-md px-3.5 py-2.5 text-sm font-semibold text-white shadow-xs focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2'
						>
							{t('Get started')}
						</Link>
						<Link href='/about' className='flex items-center justify-center gap-2 text-sm leading-6 font-semibold'>
							<span>{t('Learn more')}</span>
							<ArrowRightIcon className='h-4 animate-pulse' />
						</Link>
					</div>

					<div className='mt-4'>
						<a
							target='_blank'
							href='https://www.producthunt.com/posts/bizmate-2?embed=true&utm_source=badge-featured&utm_medium=badge&utm_souce=badge-bizmate&#0045;2'
						>
							{/* eslint-disable-next-line @next/next/no-img-element */}
							<img
								width={250}
								height={54}
								style={{ width: '250px', height: '54px' }}
								alt={t('Bizmate - Streamline your organization workflow | Product Hunt')}
								src='https://api.producthunt.com/widgets/embed-image/v1/featured.svg?post_id=491314&theme=light'
							/>
						</a>
					</div>
				</div>

				<div className='@vsm:mt-24 @vlg:ms-10 @vlg:me-0 @vlg:mt-0 @vlg:max-w-none @vlg:flex-none @vxl:ms-32 mx-auto mt-16 flex max-w-2xl'>
					<div className='@vsm:max-w-5xl @vlg:max-w-none max-w-3xl flex-none'>
						{/* eslint-disable-next-line @next/next/no-img-element */}
						<img alt={t('App screenshot')} src='/formsScreenshot.png' className='w-[50rem] rounded-md bg-white/5 shadow-2xl ring-1 ring-white/10' />
					</div>
				</div>
			</div>
		</HomeBackgroundWithSvg>
	);
}
