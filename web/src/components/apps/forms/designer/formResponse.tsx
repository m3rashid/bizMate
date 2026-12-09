'use client';

import { useGetSingleFormById } from '@/api/forms/client';
import { useGetFormResponseQuery } from '@/api/forms/formResponses';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { PageLoader } from '@/components/lib/loaders';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { Pagination } from '@/components/lib/pagination';
import { SimpleTable } from '@/components/lib/simpleTable';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ } from '@/utils/constants';
import ChartBarIcon from '@heroicons/react/24/outline/ChartBarIcon';
import Link from 'next/link';
import { FormEvent, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { FormResponseDetail } from './formResponseDetail';

type FormResponseTableProps = { workspaceId: string; formId: string };
export function FormResponsesTable(props: FormResponseTableProps) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const [page, setPage] = useState(1);
	const [search, setSearch] = useState('');
	const [appliedSearch, setAppliedSearch] = useState('');
	const [from, setFrom] = useState('');
	const [to, setTo] = useState('');
	const [selectedResponseId, setSelectedResponseId] = useState<string | null>(null);
	const [detailOpen, setDetailOpen] = useState(false);

	const { data: formRes } = useGetSingleFormById(props.workspaceId, props.formId);
	const { data: formResponses, isPending: isFormResponseFetchPending } = useGetFormResponseQuery(
		props.workspaceId,
		props.formId,
		page,
		formRes,
		t,
		{ search: appliedSearch, from, to }
	);

	if (!hasPermission('form_responses', PERMISSION_READ) || !formRes || !formResponses) return <UnAuthorizedPage />;
	if (isFormResponseFetchPending) return <PageLoader />;

	function onSearch(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		setPage(1);
		setAppliedSearch(search);
	}

	const actionsColumn = {
		title: t('Actions'),
		dataKey: 'id',
		render: ({ row }: { row: any }) => (
			<Button
				size='small'
				variant='simple'
				onClick={() => {
					setSelectedResponseId(row.id);
					setDetailOpen(true);
				}}
			>
				{t('View')}
			</Button>
		),
	};

	return (
		<>
			<form className='mb-4 flex flex-wrap items-end gap-2' onSubmit={onSearch}>
				<Input rootClassName='max-w-xs' name='search' label={t('Search responses')} value={search} onChange={(e) => setSearch(e.target.value)} />
				<Input
					rootClassName='max-w-44'
					name='from'
					type='date'
					label={t('From')}
					value={from}
					onChange={(e) => {
						setPage(1);
						setFrom(e.target.value);
					}}
				/>
				<Input
					rootClassName='max-w-44'
					name='to'
					type='date'
					label={t('To')}
					value={to}
					onChange={(e) => {
						setPage(1);
						setTo(e.target.value);
					}}
				/>
				<Button size='small' type='submit' variant='simple'>
					{t('Search')}
				</Button>
			</form>

			<SimpleTable<any>
				rootClassName='w-full'
				description={formRes?.data.description}
				data={formResponses.data?.docs || []}
				columns={[...(formResponses.tableData || []), actionsColumn]}
				title={t('Form Responses ({{title}})', { title: formRes?.data.title })}
				tableExportprops={{ tableName: 'form_response_table', workspaceId: props.workspaceId, formId: props.formId }}
				otherActions={
					<Link href={`/app/${props.workspaceId}/forms/${props.formId}/analytics`}>
						<Button size='small' LeftIcon={<ChartBarIcon className='h-4 w-4' />}>
							{t('Analytics')}
						</Button>
					</Link>
				}
				emptyState={
					<div className='flex h-72 flex-col items-center justify-center gap-4 rounded-md border-2 border-gray-200'>
						<div className='text-center'>
							<h3 className='text-lg font-semibold text-gray-800'>{t('No responses')}</h3>
							<p className='text-sm text-gray-500'>{t('Share the form link for your audience')}</p>
						</div>
					</div>
				}
			/>

			<Pagination
				{...{
					...formResponses.data,
					onNextClick: () => setPage((p) => p + 1),
					onPreviousClick: () => setPage((p) => (p != 1 ? p - 1 : p)),
				}}
			/>

			<FormResponseDetail
				workspaceId={props.workspaceId}
				formId={props.formId}
				form={formRes.data}
				responseId={selectedResponseId}
				open={detailOpen}
				setOpen={setDetailOpen}
			/>
		</>
	);
}
