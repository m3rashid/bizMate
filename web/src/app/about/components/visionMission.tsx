'use client';

import { useTranslation } from 'react-i18next';

export function VisionMissionSection() {
	const { t } = useTranslation();
	return (
		<div className='mx-auto mt-16 flex max-w-7xl flex-col gap-8 px-6 sm:mt-24 md:flex-row lg:px-8'>
			<div className='mx-auto max-w-7xl px-6 lg:px-8'>
				<div className='mx-auto max-w-2xl lg:mx-0'>
					<h2 className='text-3xl font-bold tracking-tight text-gray-900 sm:text-4xl'>{t('Our Vision')}</h2>
					<p className='mt-6 text-lg leading-8 text-gray-600'>
						{t(
							'To empower businesses of all sizes with a unified platform that simplifies management, enhances productivity, and drives growth through intuitive tools and actionable insights.'
						)}
					</p>
				</div>
			</div>

			<div className='mx-auto max-w-7xl px-6 lg:px-8'>
				<div className='mx-auto max-w-2xl lg:mx-0'>
					<h2 className='text-3xl font-bold tracking-tight text-gray-900 sm:text-4xl'>{t('Our mission')}</h2>
					<div className='mt-6 lg:w-full lg:max-w-2xl lg:flex-auto'>
						<p className='text-xl leading-8 text-gray-600'>
							{t('Our mission is to deliver an all-in-one business management solution that evolves with your needs.')}
						</p>
						<div className='mt-10 max-w-xl text-base leading-7 text-gray-700'>
							<p>
								{t(
									'We provide powerful tools for form creation, response management, and analytics, project management, team collaboration, HR, and CRM. Everything you need to run your business in one place.'
								)}
							</p>
							<p className='mt-10'>
								{t('We strive to make business operations seamless, enabling our customers to focus on what truly matters—growing their business.')}
							</p>
						</div>
					</div>
				</div>
			</div>
		</div>
	);
}
