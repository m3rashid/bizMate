import { ForgotPasswordForm } from '@/views/auth/components/forgotPasswordForm';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/auth/forgot-password')({
	component: ForgotPasswordForm,
	head: () => metadataToHead(createDefaultMeta('Forgot Password', 'Reset your Bizmate password')),
});
