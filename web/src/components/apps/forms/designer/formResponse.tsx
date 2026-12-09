'use client';

import { useGetSingleFormById } from '@/api/forms/client';
import { useGetFormResponseQuery } from '@/api/forms/formResponses';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { PageLoader } from '@/components/lib/loaders';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { Pagination } from '@/components/lib/pagination';
import { SimpleTable } from '@/components/lib/simpleTable';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ } from '@/utils/constants';
import { useGetWorkspaceMembersQuery } from '@/api/workspaces/client';
import ChartBarIcon from '@heroicons/react/24/outline/ChartBarIcon';
import Link from 'next/link';
import { FormEvent, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { FormResponseDetail } from './formResponseDetail';

type FormResponseTableProps = { workspaceId: string; formId: string; initialResponseId?: string };
export function FormResponsesTable(props: FormResponseTableProps) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const [page, setPage] = useState(1);
	const [search, setSearch] = useState('');
	const [appliedSearch, setAppliedSearch] = useState('');
	const [from, setFrom] = useState('');
	const [to, setTo] = useState('');
	const [status, setStatus] = useState('');
	const [assignee, setAssignee] = useState('');
	// a notification deep links straight to its response
	const [selectedResponseId, setSelectedResponseId] = useState<string | null>(props.initialResponseId ?? null);
	const [detailOpen, setDetailOpen] = useState(!!props.initialResponseId);

	// same-route navigation keeps the component mounted, so a deep link must
	// re-open the detail when the response param changes
	useEffect(() => {
		if (!props.initialResponseId) return;
		setSelectedResponseId(props.initialResponseId);
		setDetailOpen(true);
	}, [props.initialResponseId]);

	const { data: formRes } = useGetSingleFormById(props.workspaceId, props.formId);
	const { data: workspaceMembers } = useGetWorkspaceMembersQuery(props.workspaceId);
	const { data: formResponses, isPending: isFormResponseFetchPending } = useGetFormResponseQuery(
		props.workspaceId,
		props.formId,
		page,
		formRes,
		t,
		{ search: appliedSearch, from, to, status, assignee }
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
				<SingleSelectInput
					className='max-w-44'
					name='status'
					label={t('Status')}
					value={status}
					onChange={(value) => {
						setPage(1);
						setStatus(value);
					}}
					options={[
						{ label: t('All'), value: '' },
						{ label: t('New'), value: 'new' },
						{ label: t('Reviewed'), value: 'reviewed' },
						{ label: t('Archived'), value: 'archived' },
					]}
				/>
				<SingleSelectInput
					className='max-w-52'
					name='assignee'
					label={t('Assignee')}
					value={assignee}
					onChange={(value) => {
						setPage(1);
						setAssignee(value);
					}}
					options={[
						{ label: t('Anyone'), value: '' },
						{ label: t('Unassigned'), value: 'unassigned' },
						...(workspaceMembers?.data ?? []).map((user) => ({ label: user.name, value: user.id })),
					]}
				/>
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
