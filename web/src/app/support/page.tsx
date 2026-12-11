import { Footer } from '@/components/home/footer';
import { TranslatedText } from '@/translations/translatedText';
import { PageContainer } from '@/components/pageContainer';
import { supportEmail } from '@/utils/constants';
import { createDefaultMeta } from '@/utils/helpers';
import { Metadata } from 'next';

const supportMailto = `mailto:${supportEmail}?subject=${encodeURIComponent('Bizmate support request')}`;

export default function SupportPage() {
	return (
		<PageContainer bodyClassName='flex flex-col'>
			<div className='mx-auto w-full max-w-3xl flex-1 px-6 py-16 sm:py-24 lg:px-8'>
				<p className='text-base font-semibold text-primary'>
					<TranslatedText text='Support' />
				</p>
				<h1 className='mt-4 text-3xl font-bold tracking-tight text-gray-900 sm:text-5xl'>
					<TranslatedText text='How can we help?' />
				</h1>
				<p className='mt-6 text-lg leading-8 text-gray-600'>
					<TranslatedText text='We can help with account access, workspace and permission issues, forms and responses, and anything that looks broken.' />
				</p>
				<p className='mt-6 text-base leading-7 text-gray-600'>
					<TranslatedText text='Email us with what you were doing, what you expected, and what happened. We usually reply within a few days.' />
				</p>
				<a
					href={supportMailto}
					className='mt-8 inline-flex w-fit rounded-md bg-primary px-3.5 py-2.5 text-sm font-semibold text-white shadow-sm hover:bg-primaryDark focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'
				>
					<TranslatedText text='Email' /> {supportEmail}
				</a>
			</div>
			<Footer currentRoute='/support' />
		</PageContainer>
	);
}

export const metadata: Metadata = createDefaultMeta('Support', 'Get help with your Bizmate account and workspaces');
