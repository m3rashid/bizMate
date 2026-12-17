import { Button } from '@/components/lib/button';
import { Chip } from '@/components/lib/chip';
import { PaginationType } from '@/utils/types';
import { useTranslation } from 'react-i18next';

type PaginationProps = PaginationType & {
	onPreviousClick: () => void;
	onNextClick: () => void;
};

export function Pagination(props: PaginationProps) {
	const { t } = useTranslation();

	if (!props.limit || !props.count) return null;
	// a single page needs no navigation: hide the bar instead of disabled arrows
	if (!props.hasPreviousPage && !props.hasNextPage) return null;

	return (
		<nav className='border-pageBg flex items-center justify-between border-b-2 bg-white p-2' aria-label={t('Pagination')}>
			<div className='@vsm:block hidden'>
				<p className='text-sm text-gray-700'>
					{t('Showing')}&nbsp;
					<span className='font-semibold'>{(props.page - 1) * props.limit + 1}</span>
					&nbsp;-&nbsp;
					<span className='font-semibold'>{Math.min(props.page * props.limit, props.totalDocs)}</span>
					&nbsp;{t('of')}&nbsp;
					<span className='font-semibold'>{props.totalDocs}</span>&nbsp;{t('results')}
				</p>
			</div>
			<div className='@vsm:justify-end flex flex-1 justify-between gap-4'>
				<Button size='small' variant='simple' disabled={!props.hasPreviousPage} onClick={props.onPreviousClick}>
					{t('Previous')}
				</Button>

				<Chip variant='simple' className='h-full'>
					{props.page}
				</Chip>

				<Button size='small' variant='simple' disabled={!props.hasNextPage} onClick={props.onNextClick}>
					{t('Next')}
				</Button>
			</div>
		</nav>
	);
}
