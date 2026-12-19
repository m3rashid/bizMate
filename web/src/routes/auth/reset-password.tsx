import { ResetPasswordForm } from '@/views/auth/components/resetPasswordForm';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/auth/reset-password')({
	validateSearch: (search: Record<string, unknown>) => ({
		token: typeof search.token === 'string' ? search.token : undefined,
	}),
	component: ResetPasswordPage,
	head: () => metadataToHead(createDefaultMeta('Reset Password', 'Choose a new password for Bizmate')),
});

function ResetPasswordPage() {
	const { token } = Route.useSearch();
	return <ResetPasswordForm token={token} />;
}
