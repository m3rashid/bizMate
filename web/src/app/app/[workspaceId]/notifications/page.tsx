import { NotificationsCenter } from '@/components/apps/notifications';
import { PageContainer } from '@/components/pageContainer';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { Metadata } from 'next';

export default async function NotificationsPage(props: NextjsPageProps<{ workspaceId: string }>) {
	const params = await props.params;
	return (
		<PageContainer workspaceId={params.workspaceId}>
			<NotificationsCenter workspaceId={params.workspaceId} />
		</PageContainer>
	);
}

export const metadata: Metadata = createDefaultMeta('Notifications', 'Everything that happened while you were away');
