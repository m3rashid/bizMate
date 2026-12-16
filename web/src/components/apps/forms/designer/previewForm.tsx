'use client';

import { FormView } from './singleFormView';
import { useGetSingleFormById } from '@/api/forms/client';
import { PageLoader } from '@/components/lib/loaders';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ } from '@/utils/constants';
import { useTranslation } from 'react-i18next';

export type PreviewFormProps = { formId: string; workspaceId: string };

export function PreviewForm(props: PreviewFormProps) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const { data, isPending } = useGetSingleFormById(props.workspaceId, props.formId);

	if (!hasPermission('form', PERMISSION_READ)) return <UnAuthorizedPage />;
	if (isPending) return <PageLoader />;

	return (
		<div className='flex w-full flex-col items-center gap-2'>
			<p className='rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-800'>
				{t('Preview only - responses are not recorded. Share the form link to collect responses.')}
			</p>
			<FormView type='preview' form={data?.data} primaryColor={data?.data.primary_color} />
		</div>
	);
}
