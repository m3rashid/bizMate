import { CreateWorkspace } from './components/chooseWorkspace';
import { WorkspaceList } from './components/workspaceList';
import { getSessionCookie, getUserFromCookie } from '@/actions/auth';
import { getQueryClientForServer } from '@/api/config';
import { prefetchWorkspaceInviteList, prefetchWorkspacesList } from '@/api/workspaces/server';
import { PageContainer } from '@/components/pageContainer';
import { WorkspaceInvites } from '@/components/workspaceInvite';
import { TranslatedText } from '@/translations/translatedText';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { dehydrate, HydrationBoundary } from '@tanstack/react-query';
import { Metadata } from 'next';

export default async function ChooseWorkspace(props: NextjsPageProps<{}, { inviteToken?: string }>) {
	const queryClient = getQueryClientForServer();
	const sessionCookie = await getSessionCookie();
	const user = await getUserFromCookie();
	if (!sessionCookie || !user) return null;

	const { inviteToken: rawInviteToken } = await props.searchParams;
	const inviteToken = typeof rawInviteToken === 'string' ? rawInviteToken : undefined;

	await prefetchWorkspacesList(queryClient, sessionCookie);
	await prefetchWorkspaceInviteList(queryClient, sessionCookie);

	return (
		<HydrationBoundary state={dehydrate(queryClient)}>
			<PageContainer currentPage='workspacePicker'>
				<h1 className='mb-8 text-2xl font-bold'>
					<TranslatedText text='Choose Workspace' />
				</h1>
				<div className='@vmd:flex-row flex flex-col justify-between gap-8'>
					<div className='flex flex-wrap items-center gap-4'>
						<WorkspaceList />
						<CreateWorkspace />
					</div>

					<div className='hover:ring-primary @vsm:min-w-96 @vmd:max-w-lg m-1 flex h-full max-h-[500px] min-w-72 items-center justify-center overflow-hidden overflow-x-hidden rounded-lg bg-white p-4 shadow-xs ring-1 ring-gray-100 hover:overflow-auto'>
						<WorkspaceInvites currentUserId={user?.userId} currentUserEmail={user?.email} inviteToken={inviteToken} />
					</div>
				</div>
			</PageContainer>
		</HydrationBoundary>
	);
}

export const metadata: Metadata = createDefaultMeta('Choose workspace');
