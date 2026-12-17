'use client';

import { features } from './featureList';
import { useTranslation } from 'react-i18next';

export function FeaturesShort() {
	const { t } = useTranslation();
	return (
		<div className='@vsm:py-32 relative isolate overflow-hidden py-24'>
			{/* eslint-disable-next-line @next/next/no-img-element */}
			<img
				loading='lazy'
				src='/hero.jpg'
				alt={t('Image showing people discussion')}
				style={{ filter: 'brightness(0.3)' }}
				className='@vmd:object-center absolute inset-0 -z-10 h-full w-full object-cover object-right'
			/>
			<div className='@vlg:px-8 mx-auto max-w-7xl px-6'>
				<h2 className='mb-8 text-4xl font-bold tracking-tight text-white'>{t('Features')}</h2>

				<div className='@vlg:mx-0 @vlg:max-w-none @vlg:grid-cols-3 @vlg:gap-8 mx-auto grid max-w-2xl grid-cols-1 gap-6'>
					{features.map((feature) => (
						<div key={feature.title} className='flex gap-x-4 rounded-xl bg-white/5 p-6 ring-1 ring-white/10 ring-inset'>
							<feature.icon aria-hidden='true' className='text-primary h-7 w-5 flex-none' />
							<div className='text-base leading-7'>
								<h3 className='text font-semibold text-white'>{t(feature.title)}</h3>
								<p className='mt-2 text-gray-300'>{t(feature.description)}</p>
							</div>
						</div>
					))}
				</div>
			</div>
		</div>
	);
}
