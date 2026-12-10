import { getSessionCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { getSingleFormById, perfetchSingleFormById } from '@/api/forms/server';
import { FormNav } from '@/components/apps/forms/formNav';
import { PreviewForm } from '@/components/apps/forms/designer/previewForm';
import { PageNotFound } from '@/components/lib/notFound';
import { PageContainer } from '@/components/pageContainer';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';

export default async function FormPreview(props: NextjsPageProps<{ workspaceId: string; formId: string }>) {
	const params = await props.params;
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();
	if (!isUuid(params.formId)) return <PageNotFound />;

	if (!(await perfetchSingleFormById(queryClient, params.workspaceId, params.formId, sessionCookie))) return <PageNotFound />;

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer workspaceId={params.workspaceId} bodyClassName='flex flex-col items-center gap-4'>
				<FormNav workspaceId={params.workspaceId} formId={params.formId} active='preview' className='min-w-80 max-w-[650px]' />

				<PreviewForm formId={params.formId} workspaceId={params.workspaceId} />
			</PageContainer>
		</HydrationBoundary>
	);
}

export async function generateMetadata(props: NextjsPageProps<{ workspaceId: string; formId: string }>): Promise<Metadata> {
	const params = await props.params;
	const sessionCookie = await getSessionCookie();
	try {
		const res = await getSingleFormById(params.workspaceId, params.formId, sessionCookie)();
		if (!res?.data) return createDefaultMeta('404 - Form not found');
		return createDefaultMeta(res.data.title, res.data.description);
	} catch {
		return createDefaultMeta('404 - Form not found');
	}
}
