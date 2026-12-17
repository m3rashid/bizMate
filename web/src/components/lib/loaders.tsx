import { cn } from '@/utils/helpers';
import Image from 'next/image';

export type LoaderProps = {
	className?: string;
};

export function PingLoader(props: LoaderProps) {
	return (
		<div
			className={cn('flex h-4 w-4 animate-ping items-center justify-center rounded-full border-4 border-primaryLight bg-primary', props.className)}
		/>
	);
}

export function LogoLoader(props: LoaderProps) {
	return <Image height={80} width={80} alt='' src='/logo.png' className={cn('h-20 w-20 animate-bounce', props.className)} />;
}

export function PageLoader(props: LoaderProps) {
	return (
		<div className='flex h-full min-h-[800px] items-center justify-center'>
			<LogoLoader {...props} />
		</div>
	);
}

export function SkeletonTable(props: { contentLength?: number }) {
	return (
		<div className='animate-pulse'>
			<div className='mb-4 flex justify-between'>
				{Array(2)
					.fill(1)
					.map((_, i) => (
						<div key={`skeleton-table-header-${i}`} className='bg-skeletonDark h-12 w-1/4 rounded' />
					))}
			</div>

			<div className='bg-skeletonDark mb-1 p-6'></div>
			{Array(props.contentLength ?? 10)
				.fill(1)
				.map((_, i) => (
					<div key={`skeleton-table-contents-${i}`} className='bg-skeletonLight mb-1 py-5' />
				))}
		</div>
	);
}

export function SkeletonCardList(props: { contentLength?: number }) {
	return (
		<div className='animate-pulse'>
			<div className='mb-4 flex justify-between'>
				{Array(2)
					.fill(1)
					.map((_, i) => (
						<div key={`skeleton-cardlist-header-${i}`} className='bg-skeletonDark h-12 w-1/4 rounded' />
					))}
			</div>

			<div className='@vsm:grid-cols-2 @vlg:grid-cols-3 @vxl:grid-cols-4 grid grid-cols-1 gap-4'>
				{Array(props.contentLength ?? 10)
					.fill(1)
					.map((_, i) => (
						<div key={`skeleton-cardlist-contents-${i}`} className='bg-skeletonLight @vsm:h-24 @vmd:h-28 mb-1 h-16 rounded-lg py-5' />
					))}
			</div>
		</div>
	);
}
