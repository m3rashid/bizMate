import { Account } from './components/account';
import { PageContainer } from '@/components/pageContainer';
import { createDefaultMeta } from '@/utils/helpers';
import { Metadata } from 'next';

export default function AccountPage() {
	return (
		<PageContainer currentPage='account'>
			<Account />
		</PageContainer>
	);
}

export const metadata: Metadata = createDefaultMeta('Account Settings');
