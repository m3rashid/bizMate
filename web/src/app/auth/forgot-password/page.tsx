import { ForgotPasswordForm } from '../components/forgotPasswordForm';
import { createDefaultMeta } from '@/utils/helpers';
import { Metadata } from 'next';

export default function ForgotPasswordPage() {
	return <ForgotPasswordForm />;
}

export const metadata: Metadata = createDefaultMeta('Forgot Password', 'Reset your Bizmate password');
