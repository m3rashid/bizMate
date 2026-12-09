import { AuthRoot } from '../components/root';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { Metadata } from 'next';

export default async function LoginPage(props: NextjsPageProps<{}, { next?: string; challenge?: string; twoFactorRequired?: string }>) {
	const { next, challenge, twoFactorRequired } = await props.searchParams;
	const twoFactorChallenge = twoFactorRequired === 'true' && typeof challenge === 'string' ? challenge : undefined;
	return <AuthRoot type='login' next={next} twoFactorChallenge={twoFactorChallenge} />;
}

export const metadata: Metadata = createDefaultMeta('Login', 'login to your account on Bizmate');
