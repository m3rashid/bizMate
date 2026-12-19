import { useCurrentUser } from '@/api/session';
import { CreateWorkspace } from '@/views/app/components/chooseWorkspace';
import { WorkspaceList } from '@/views/app/components/workspaceList';
import { PageContainer } from '@/components/pageContainer';
import { WorkspaceInvites } from '@/components/workspaceInvite';
import { metadataToHead } from '@/compat/metadata';
import { TranslatedText } from '@/translations/translatedText';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/')({
	validateSearch: (search: Record<string, unknown>) => ({
		inviteToken: typeof search.inviteToken === 'string' ? search.inviteToken : undefined,
	}),
	component: ChooseWorkspace,
	head: () => metadataToHead(createDefaultMeta('Choose workspace')),
});

function ChooseWorkspace() {
	const { inviteToken } = Route.useSearch();
	// the /app guard has already loaded this query
	const { data } = useCurrentUser();
	const user = data?.data;

	return (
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
					<WorkspaceInvites currentUserId={user?.id ?? ''} currentUserEmail={user?.email} inviteToken={inviteToken} />
				</div>
			</div>
		</PageContainer>
	);
}
