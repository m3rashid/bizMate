import { VerifyEmailForm } from '@/views/auth/components/verifyEmail';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/auth/verify-email')({
	validateSearch: (search: Record<string, unknown>) => ({
		token: typeof search.token === 'string' ? search.token : undefined,
	}),
	component: VerifyEmailPage,
	head: () => metadataToHead(createDefaultMeta('Verify Email', 'Verify your email address for Bizmate')),
});

function VerifyEmailPage() {
	const { token } = Route.useSearch();
	return <VerifyEmailForm token={token} />;
}
