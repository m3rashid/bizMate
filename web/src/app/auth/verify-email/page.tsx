import { VerifyEmailForm } from '../components/verifyEmail';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { Metadata } from 'next';
import { cookies } from 'next/headers';

export default async function VerifyEmailPage(props: NextjsPageProps<{}, { token?: string }>) {
	const { token } = await props.searchParams;
	// the last email typed on a login/register form, so a resend can prefill it
	const lastEmail = (await cookies()).get('last-auth-email')?.value;
	return <VerifyEmailForm token={token} defaultEmail={lastEmail ? decodeURIComponent(lastEmail) : undefined} />;
}

export const metadata: Metadata = createDefaultMeta('Verify Email', 'Verify your email address for Bizmate');
