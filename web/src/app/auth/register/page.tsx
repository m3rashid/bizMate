import { AuthRoot } from '../components/root';
import { createDefaultMeta } from '@/utils/helpers';
import { NextjsPageProps } from '@/utils/types';
import { Metadata } from 'next';

export default async function Register(props: NextjsPageProps<{}, { next?: string }>) {
	const { next } = await props.searchParams;
	return <AuthRoot type='register' next={next} />;
}

export const metadata: Metadata = createDefaultMeta('Register', 'Register for Bizmate');
