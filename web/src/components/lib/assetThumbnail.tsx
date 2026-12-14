'use client';

import { cn } from '@/utils/helpers';
import DocumentIcon from '@heroicons/react/24/outline/DocumentIcon';
import FilmIcon from '@heroicons/react/24/outline/FilmIcon';
import PhotoIcon from '@heroicons/react/24/outline/PhotoIcon';
import { useEffect, useState } from 'react';

export type AssetThumbnailProps = {
	// authenticated API endpoint that redirects to the preview jpg
	src: string;
	name: string;
	contentType?: string;
	className?: string;
};

// The preview is generated asynchronously after upload, so the first requests
// can 404 while the worker is still rendering: retry a few times before
// settling on the icon fallback.
const retryDelays = [2000, 5000, 10000];

export function AssetThumbnail(props: AssetThumbnailProps) {
	const [attempt, setAttempt] = useState(0);
	const [failed, setFailed] = useState(false);

	useEffect(() => {
		if (!failed || attempt >= retryDelays.length) return;
		const timer = setTimeout(() => {
			setFailed(false);
			setAttempt(attempt + 1);
		}, retryDelays[attempt]);
		return () => clearTimeout(timer);
	}, [failed, attempt]);

	const box = props.className ?? 'h-10 w-10';

	if (failed) {
		const Icon = props.contentType?.startsWith('image/') ? PhotoIcon : props.contentType?.startsWith('video/') ? FilmIcon : DocumentIcon;
		return (
			<span className={cn('flex shrink-0 items-center justify-center rounded bg-gray-100', box)}>
				<Icon className='h-5 w-5 text-gray-500' aria-hidden='true' />
			</span>
		);
	}

	return (
		// eslint-disable-next-line @next/next/no-img-element
		<img
			key={attempt}
			src={`${props.src}?attempt=${attempt}`}
			alt={props.name}
			onError={() => setFailed(true)}
			className={cn('shrink-0 rounded object-contain', box)}
		/>
	);
}
