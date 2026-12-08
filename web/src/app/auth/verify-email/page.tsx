import { VerifyEmailForm } from '../components/verifyEmail';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { Metadata } from 'next';

export default async function VerifyEmailPage(props: NextjsPageProps<{}, { token?: string }>) {
	const { token } = await props.searchParams;
	return <VerifyEmailForm token={token} />;
}

export const metadata: Metadata = createDefaultMeta('Verify Email', 'Verify your email address for Bizmate');
