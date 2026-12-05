import { ResetPasswordForm } from '../components/resetPasswordForm';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { Metadata } from 'next';

export default async function ResetPasswordPage(props: NextjsPageProps<{}, { token?: string }>) {
	const { token } = await props.searchParams;
	return <ResetPasswordForm token={token} />;
}

export const metadata: Metadata = createDefaultMeta('Reset Password', 'Choose a new password for Bizmate');
