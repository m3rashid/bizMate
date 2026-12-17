'use client';

import { HomeBackgroundWithSvg } from '@/components/home/homeBgSvg';
import { useTranslation } from 'react-i18next';

const imgClassName = 'aspect-[2/3] w-full rounded-xl bg-gray-900/5 object-cover shadow-lg';
const imgBottomDivClassName = 'pointer-events-none absolute inset-0 rounded-xl ring-1 ring-inset ring-gray-900/10';

const imagesGrid = [
	'https://images.unsplash.com/photo-1557804506-669a67965ba0?ixlib=rb-4.0.3&ixid=MnwxMjA3fDB8MHxwaG90by1wYWdlfHx8fGVufDB8fHx8&auto=format&fit=crop&h=528&q=80',
	'https://images.unsplash.com/photo-1485217988980-11786ced9454?ixlib=rb-4.0.3&ixid=MnwxMjA3fDB8MHxwaG90by1wYWdlfHx8fGVufDB8fHx8&auto=format&fit=crop&h=528&q=80',
	'https://images.unsplash.com/photo-1559136555-9303baea8ebd?ixlib=rb-4.0.3&ixid=MnwxMjA3fDB8MHxwaG90by1wYWdlfHx8fGVufDB8fHx8&auto=format&fit=crop&crop=focalpoint&fp-x=.4&w=396&h=528&q=80',
	'https://images.unsplash.com/photo-1670272504528-790c24957dda?ixlib=rb-4.0.3&ixid=MnwxMjA3fDF8MHxwaG90by1wYWdlfHx8fGVufDB8fHx8&auto=format&fit=crop&crop=left&w=400&h=528&q=80',
	'https://images.unsplash.com/photo-1670272505284-8faba1c31f7d?ixlib=rb-4.0.3&ixid=MnwxMjA3fDF8MHxwaG90by1wYWdlfHx8fGVufDB8fHx8&auto=format&fit=crop&h=528&q=80',
];

export function HeroSection() {
	const { t } = useTranslation();
	return (
		<HomeBackgroundWithSvg>
			<div className='@vsm:h-[calc(100vh-48px)] @vsm:pt-6 @vlg:px-8 mx-auto max-h-[120vh] max-w-7xl px-6 pt-16 pb-32'>
				<div className='@vlg:mx-0 @vlg:flex @vlg:max-w-none @vlg:items-center mx-auto max-w-2xl gap-x-14'>
					<div className='@vlg:shrink-0 @vxl:max-w-2xl w-full max-w-xl'>
						<h1 className='@vsm:text-6xl text-4xl font-bold tracking-tight text-gray-900'>{t("We're changing the way people manage business")}</h1>
						<p className='@vsm:max-w-md @vlg:max-w-none relative mt-6 text-lg leading-8 text-gray-600'>
							{t(
								"Managing a business is hard. Bizmate makes it easy. From project management, teams management, forms and surveys, to analytics, and much more. We've got you covered."
							)}
						</p>
					</div>

					<div className='@vsm:-mt-36 @vsm:justify-start @vsm:ps-20 @vlg:mt-0 @vlg:ps-0 mt-16 flex justify-end gap-8'>
						<div className='@vsm:ms-0 @vsm:pt-80 @vlg:order-last @vlg:pt-36 @vxl:order-none @vxl:pt-80 ms-auto w-44 flex-none space-y-8 pt-32'>
							<div className='relative'>
								{/* eslint-disable-next-line @next/next/no-img-element */}
								<img alt={t('Random people image')} src={imagesGrid[0]} className={imgClassName} />
								<div className={imgBottomDivClassName} />
							</div>
						</div>
						<div className='@vsm:me-0 @vsm:pt-52 @vlg:pt-36 me-auto w-44 flex-none space-y-8'>
							<div className='relative'>
								{/* eslint-disable-next-line @next/next/no-img-element */}
								<img alt={t('Random people image')} src={imagesGrid[1]} className={imgClassName} />
								<div className={imgBottomDivClassName} />
							</div>
							<div className='relative'>
								{/* eslint-disable-next-line @next/next/no-img-element */}
								<img alt={t('Random people image')} src={imagesGrid[2]} className={imgClassName} />
								<div className={imgBottomDivClassName} />
							</div>
						</div>
						<div className='@vsm:pt-0 w-44 flex-none space-y-8 pt-32'>
							<div className='relative'>
								{/* eslint-disable-next-line @next/next/no-img-element */}
								<img alt={t('Random people image')} src={imagesGrid[3]} className={imgClassName} />
								<div className={imgBottomDivClassName} />
							</div>
							<div className='relative'>
								{/* eslint-disable-next-line @next/next/no-img-element */}
								<img alt={t('Random people image')} src={imagesGrid[4]} className={imgClassName} />
								<div className={imgBottomDivClassName} />
							</div>
						</div>
					</div>
				</div>
			</div>
		</HomeBackgroundWithSvg>
	);
}
