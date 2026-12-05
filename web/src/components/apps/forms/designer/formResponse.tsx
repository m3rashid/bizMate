'use client';

import { useGetSingleFormById } from '@/api/forms/client';
import { useGetFormResponseQuery } from '@/api/forms/formResponses';
import { Button } from '@/components/lib/button';
import { PageLoader } from '@/components/lib/loaders';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { Pagination } from '@/components/lib/pagination';
import { SimpleTable } from '@/components/lib/simpleTable';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ } from '@/utils/constants';
import ChartBarIcon from '@heroicons/react/24/outline/ChartBarIcon';
import Link from 'next/link';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

type FormResponseTableProps = { workspaceId: string; formId: string };
export function FormResponsesTable(props: FormResponseTableProps) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const [page, setPage] = useState(1);
	const { data: formRes } = useGetSingleFormById(props.workspaceId, props.formId);
	const { data: formResponses, isPending: isFormResponseFetchPending } = useGetFormResponseQuery(props.workspaceId, props.formId, page, formRes, t);

	if (!hasPermission('form_responses', PERMISSION_READ) || !formRes || !formResponses) return <UnAuthorizedPage />;
	if (isFormResponseFetchPending) return <PageLoader />;

	return (
		<>
			<SimpleTable<any>
				rootClassName='w-full'
				description={formRes?.data.description}
				data={formResponses.data?.docs || []}
				columns={formResponses.tableData || []}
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
		</>
	);
}
