import { AuthRoot } from '../components/root';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { Metadata } from 'next';

export default async function LoginPage(props: NextjsPageProps<{}, { next?: string }>) {
	const { next } = await props.searchParams;
	return <AuthRoot type='login' next={next} />;
}

export const metadata: Metadata = createDefaultMeta('Login', 'login to your account on Bizmate');
