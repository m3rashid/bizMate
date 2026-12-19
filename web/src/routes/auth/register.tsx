import { AuthRoot } from '@/views/auth/components/root';
import { currentUserQuery } from '@/api/session';
import { metadataToHead } from '@/compat/metadata';
import { safeNextAppPath } from '@/utils/authRedirect';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute, useNavigate } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { useEffect } from 'react';

export const Route = createFileRoute('/auth/register')({
	validateSearch: (search: Record<string, unknown>) => ({
		next: typeof search.next === 'string' ? search.next : undefined,
	}),
	component: RegisterPage,
	head: () => metadataToHead(createDefaultMeta('Register', 'Register for Bizmate')),
});

function RegisterPage() {
	const { next } = Route.useSearch();
	const navigate = useNavigate();
	const { data } = useQuery(currentUserQuery);
	useEffect(() => {
		if (data?.data) navigate({ href: safeNextAppPath(next, window.location.origin) ?? '/app', replace: true });
	}, [data, next, navigate]);

	return <AuthRoot type='register' next={next} />;
}
