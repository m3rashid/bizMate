import { useNavigate } from '@tanstack/react-router';

import { apiClient } from '@/api/config';
import { Button, ButtonProps } from '@/components/lib/button';
import { DataListHeader } from '@/components/lib/dataListHeader';
import { EmptyState } from '@/components/lib/emptyState';
import { SkeletonCardList } from '@/components/lib/loaders';
import { MasonryGrid, MasonryGridProps } from '@/components/lib/masonry';
import { Pagination } from '@/components/lib/pagination';
import { TableExportProps } from '@/components/lib/tableExport';
import { useSearchParamsState } from '@/hooks/helpers';
import { cn } from '@/utils/helpers';
import { ApiResponse, DbRow, PaginationResponse } from '@/utils/types';
import PlusIcon from '@heroicons/react/24/outline/PlusIcon';
import { useQuery } from '@tanstack/react-query';
import qs from 'query-string';
import { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

export type CardListProps<T> = {
	pageSize?: number;
	tableExportprops?: TableExportProps;
	paginateUrl: string;
	workspaceId: string;
	queryKeys: string[];
	title?: string;
	description?: string;
	addButtonLink?: string;
	addButtonProps?: ButtonProps;
	queryParams?: Record<string, string | undefined>;
	rootClassName?: string;
	onEdit?: (item: T) => void;
	emptyState?: ReactNode;
	defaultEmptyStateName?: string;
	otherActions?: ReactNode;
	cardRenderer: (item: T) => ReactNode;
	masonryProps?: Pick<MasonryGridProps, 'className' | 'columnsCountBreakPoints'>;
};

export function CardList<T extends DbRow>(props: CardListProps<T>) {
	const navigate = useNavigate();
	const { t } = useTranslation();
	const locationSearch = qs.parse(typeof window !== 'undefined' ? window.location.search : '');
	const [page, setPage] = useSearchParamsState('page', locationSearch.page?.toString() || '1');
	const queryParams = qs.stringify(props.queryParams ?? {}, { skipEmptyString: true, skipNull: true });

	const {
		refetch,
		isPending,
		isFetching,
		data: result,
	} = useQuery({
		// workspace and URL belong in the key: the same queryKeys are reused across workspaces and endpoints
		queryKey: [...props.queryKeys, props.workspaceId, props.paginateUrl, page, queryParams],
		queryFn: () =>
			apiClient<ApiResponse<PaginationResponse<T>>>(
				`${props.paginateUrl}${props.paginateUrl.includes('?') ? '&' : '?'}page=${page}&limit=${props.pageSize || 15}${queryParams ? `&${queryParams}` : ''}`
			),
		staleTime: 0,
		refetchOnMount: 'always',
		refetchOnWindowFocus: true,
	});

	if (isPending) return <SkeletonCardList />;
	return (
		<div className={cn('h-full w-full', props.rootClassName)}>
			<DataListHeader
				{...{
					refetch,
					isFetching,
					title: props.title,
					description: props.description,
					workspaceId: props.workspaceId,
					otherActions: props.otherActions,
					addButtonLink: props.addButtonLink,
					addButtonProps: props.addButtonProps,
					tableExportprops: props.tableExportprops,
					defaultEmptyStateName: props.defaultEmptyStateName,
				}}
			/>

			{result && result.data.docs.length > 0 ? (
				<MasonryGrid
					columnsCountBreakPoints={{ 350: 1, 700: 2, 1050: 3, 1400: 4, 1750: 5 }}
					{...props.masonryProps}
					className={cn('col-span-1 @vmd:col-span-2 @vlg:col-span-3', props.masonryProps?.className)}
					gutter='1rem'
					masonryClassName='mb-4'
				>
					{result.data.docs.map((item) => (
						<props.cardRenderer key={item.id} {...item} />
					))}
				</MasonryGrid>
			) : props.emptyState ? (
				props.emptyState
			) : props.defaultEmptyStateName ? (
				<EmptyState
					title={`${t('No')} ${t(props.defaultEmptyStateName)} ${t('found')}`}
					description={t('Get started by creating one')}
					action={
						props.addButtonLink ? (
							<Button
								LeftIcon={<PlusIcon className='h-5 w-5' />}
								onClick={() => navigate({ href: props.addButtonLink || '' })}
								label={props.addButtonProps?.label ?? `${t('Create')} ${t(props.title || props.defaultEmptyStateName || '')}`}
								{...props.addButtonProps}
							/>
						) : undefined
					}
				/>
			) : null}

			{result ? (
				<Pagination
					{...{
						page: result?.data.page,
						count: result?.data.count,
						limit: result?.data.limit,
						totalDocs: result?.data.totalDocs,
						hasNextPage: result?.data.hasNextPage,
						hasPreviousPage: result?.data.hasPreviousPage,
						onNextClick: () => setPage((prev) => (parseInt(prev) + 1).toString()),
						onPreviousClick: () =>
							setPage((prev) => {
								if (parseInt(prev) === 1) return prev;
								return (parseInt(prev) - 1).toString();
							}),
					}}
				/>
			) : null}
		</div>
	);
}
