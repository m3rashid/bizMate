
import { parseFormFields } from './parseFormResponseFields';
import { WorkspaceMember } from '@/api/workspaces/members';
import { Button } from '@/components/lib/button';
import { Chip } from '@/components/lib/chip';
import { Modal } from '@/components/lib/modal';
import { TableColumn } from '@/components/lib/table';
import { Form, FormResponse, PaginationResponse } from '@/utils/types';
import { lazyComponent } from '@/components/lib/lazy';
import { useState } from 'react';
import { useTranslation } from 'react-i18next';

const ShowRichText = lazyComponent(() => import('@/components/lib/showRichText').then((mod) => ({ default: mod.ShowRichText })));

export type FormResponsesType = {
	form: Form;
};

function ShowRichTextData(props: { data: any; label: string }) {
	const { t } = useTranslation();
	const [modalOpen, setModalOpen] = useState(false);
	return (
		<>
			<Button size='small' onClick={() => setModalOpen(true)}>
				{t('Show Contents')}
			</Button>
			<Modal open={modalOpen} setOpen={setModalOpen} title={props.label}>
				<ShowRichText data={props.data} className='border-borderColor my-0 border-2 p-0 shadow-none' />
			</Modal>
		</>
	);
}

export function parseFormResponses(
	form: Form,
	data: PaginationResponse<FormResponse>,
	members: WorkspaceMember[],
	t: (key: string) => string,
	formatDateTime: (value: Date | string | number, options?: { time?: boolean; year?: boolean }) => string
): { data: PaginationResponse<FormResponse>; tableData: Array<TableColumn<any>> } {
	try {
		if (!Array.isArray(form.form_body)) throw new Error('Invalid form body');
		const formFields = parseFormFields(form.form_body);
		const memberNameById = new Map(members.map((member) => [member.id, member.name]));
		const memberName = (id?: string | null) => (id ? (memberNameById.get(id) ?? id) : null);

		const formFieldKeys = Object.keys(formFields);
		const responses: Array<FormResponse> = [];
		for (let i = 0; i < data.docs.length; i++) {
			try {
				// copy before normalizing: the doc is held by the React Query cache
				const formRes = { ...(data.docs[i].response as any) };
				for (let j = 0; j < formFieldKeys.length; j++) {
					if (typeof formRes[formFieldKeys[j]] !== 'boolean' && !formRes[formFieldKeys[j]]) formRes[formFieldKeys[j]] = 'N/A';
				}

				responses.push({
					...formRes,
					id: data.docs[i].id,
					device_ip: data.docs[i].device_ip,
					createdAt: data.docs[i].created_at,
					status: data.docs[i].status,
					assignee_id: data.docs[i].assignee_id,
					createdByUser: data.docs[i].created_by_id,
				});
			} catch (err) {
				console.error('Error in parsing form response: ', err);
				continue;
			}
		}

		const fieldColumns = Object.entries(formFields).flatMap<TableColumn<any>>(([name, [label, _, isRichTextField]]) =>
			isRichTextField
				? [
						{
							title: label,
							dataKey: name,
							render: ({ row }: { row: Record<string, any> }) => <ShowRichTextData data={row[name]} label={label} />,
						},
					]
				: [{ title: label, dataKey: name }]
		);

		return {
			data: { ...data, docs: responses },
			tableData: [
				...fieldColumns,
				{ title: t('Created At'), dataKey: 'createdAt', render: ({ row }: { row: any }) => formatDateTime(row.createdAt) },
				{ title: t('Status'), dataKey: 'status', render: ({ row }: { row: any }) => <Chip size='small'>{t(row.status || 'New')}</Chip> },
				{ title: t('Assignee'), dataKey: 'assignee_id', render: ({ row }: { row: any }) => memberName(row.assignee_id) ?? '-' },
				{
					title: t('Submitted By'),
					dataKey: 'createdByUser',
					render: ({ row }: { row: any }) => <span className='text-disabled text-sm'>{memberName(row.createdByUser) ?? t('Anonymous')}</span>,
				},
			],
		};
	} catch {
		return { data: data, tableData: [] };
	}
}
