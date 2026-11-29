import { getSessionCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { getSingleFormById, perfetchSingleFormById } from '@/api/forms/server';
import { FormFillup } from '@/components/apps/forms/designer/fillForm';
import { PageNotFound } from '@/components/lib/notFound';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';

export default async function FillForm(props: NextjsPageProps<{ workspaceId: string; formId: string }>) {
	const params = await props.params;
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();

	if (!isUuid(params.formId)) return <PageNotFound />;

	await perfetchSingleFormById(queryClient, params.workspaceId, params.formId);

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<div className='flex justify-center p-4'>
				<FormFillup formId={params.formId} workspaceId={params.workspaceId} loggedIn={!!sessionCookie} />
			</div>
		</HydrationBoundary>
	);
}

export async function generateMetadata(props: NextjsPageProps<{ workspaceId: string; formId: string }>): Promise<Metadata> {
	const params = await props.params;
	const res = await getSingleFormById(params.workspaceId, params.formId)();
	if (!res) return createDefaultMeta('404 - Form not found');
	const description = res.data.description ? res.data.description : `Fill the ${res.data.title} form`;
	return {
		...createDefaultMeta(res.data.title, description),
		classification: 'form',
	};
}
