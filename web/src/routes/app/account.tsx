import { Account } from '@/views/app/account/components/account';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/app/account')({
	component: AccountPage,
	head: () => metadataToHead(createDefaultMeta('Account Settings')),
});

function AccountPage() {
	return (
		<PageContainer currentPage='account'>
			<Account />
		</PageContainer>
	);
}
