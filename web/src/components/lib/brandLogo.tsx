'use client';

import { cn } from '@/utils/helpers';
import Image from 'next/image';
import { useTranslation } from 'react-i18next';

export type BrandLogoProps = {
	className?: string;
	imgClassName?: string;
	viewTransitionName?: string;
};

export function BrandLogo(props: BrandLogoProps) {
	const { t } = useTranslation();
	return (
		<div className={cn('flex items-center justify-center', props.className)}>
			<Image
				height={96}
				width={96}
				src='/logo.png'
				alt={t('Brand Logo')}
				style={props.viewTransitionName ? { viewTransitionName: props.viewTransitionName } : undefined}
				className={cn('h-24 w-24 rounded-lg', props.imgClassName)}
			/>
		</div>
	);
}
