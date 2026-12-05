import { getSessionCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { getSingleFormById, perfetchSingleFormById } from '@/api/forms/server';
import { PreviewForm } from '@/components/apps/forms/designer/previewForm';
import { Button } from '@/components/lib/button';
import { PageNotFound } from '@/components/lib/notFound';
import { PageContainer } from '@/components/pageContainer';
import { TranslatedText } from '@/translations/translatedText';
import { createDefaultMeta, isUuid } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';
import Link from 'next/link';

export default async function FormPreview(props: NextjsPageProps<{ workspaceId: string; formId: string }>) {
	const params = await props.params;
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();
	if (!isUuid(params.formId)) return <PageNotFound />;

	if (!(await perfetchSingleFormById(queryClient, params.workspaceId, params.formId, sessionCookie))) return <PageNotFound />;

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer workspaceId={params.workspaceId} bodyClassName='flex flex-col items-center gap-4'>
				<div className='flex w-full min-w-80 max-w-[650px] justify-between'>
					<Link href={`/app/${params.workspaceId}/forms`}>
						<Button size='small' variant='simple'>
							<TranslatedText text='Back to Forms' />
						</Button>
					</Link>
					<Link href={`/app/${params.workspaceId}/forms/${params.formId}/designer`}>
						<Button size='small'><TranslatedText text='Go to Designer' /></Button>
					</Link>
				</div>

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
