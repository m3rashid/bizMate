'use client';

import Link from '@/compat/link';
import { useTranslation } from 'react-i18next';

export const footerLinks = [
	{ name: 'Home', href: '/' },
	{ name: 'About', href: '/about' },
	{ name: 'Changelogs', href: '/changelogs' },
	{ name: 'Support', href: '/support' },
] as const;

type FooterLink = (typeof footerLinks)[number]['href'];

export function Footer(props: { currentRoute: FooterLink }) {
	const { t } = useTranslation();
	return (
		<footer>
			<div className='@vsm:py-16 @vlg:px-8 mx-auto max-w-7xl overflow-hidden px-6 py-12'>
				<nav aria-label={t('Footer')} className='@vsm:flex @vsm:justify-center @vsm:space-x-12 -mb-6 columns-2'>
					{footerLinks
						.filter((x) => x.href != props.currentRoute)
						.map((item) => (
							<div key={item.name} className='flex items-center py-3'>
								<Link href={item.href} className='text-sm leading-6 text-gray-600 hover:text-gray-900'>
									{t(item.name)}
								</Link>
							</div>
						))}
				</nav>
				<p className='mt-8 text-center text-xs leading-5 text-gray-500'>
					&copy; {new Date().getFullYear()} Bizmate, {t('All rights reserved.')}
				</p>
			</div>
		</footer>
	);
}
