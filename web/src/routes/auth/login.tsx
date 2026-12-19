import { currentUserQuery } from '@/api/session';
import { AuthRoot } from '@/views/auth/components/root';
import { metadataToHead } from '@/compat/metadata';
import { safeNextAppPath } from '@/utils/authRedirect';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { useEffect } from 'react';

export const Route = createFileRoute('/auth/login')({
	validateSearch: (search: Record<string, unknown>): { next?: string; challenge?: string; twoFactorRequired?: boolean } => ({
		next: typeof search.next === 'string' ? search.next : undefined,
		challenge: typeof search.challenge === 'string' ? search.challenge : undefined,
		// the router's search parser turns "true" into a boolean; keep the validated value identical to the parsed one
		twoFactorRequired: search.twoFactorRequired === true || search.twoFactorRequired === 'true' ? true : undefined,
	}),
	component: LoginPage,
	head: () => metadataToHead(createDefaultMeta('Login', 'login to your account on Bizmate')),
});

function LoginPage() {
	const { next, challenge, twoFactorRequired } = Route.useSearch();
	const twoFactorChallenge = twoFactorRequired && challenge ? challenge : undefined;
	const navigate = useNavigate();
	// a completed login (form, OAuth callback with ?success=true, or an already signed-in visit) leaves this page
	const { data } = useQuery(currentUserQuery);
	useEffect(() => {
		if (data?.data) navigate({ href: safeNextAppPath(next, window.location.origin) ?? '/app', replace: true });
	}, [data, next, navigate]);

	return <AuthRoot type='login' next={next} twoFactorChallenge={twoFactorChallenge} />;
}

