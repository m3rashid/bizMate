import { Footer } from '@/components/home/footer';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { TranslatedText } from '@/translations/translatedText';
import { supportEmail } from '@/utils/constants';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

const supportMailto = `mailto:${supportEmail}?subject=${encodeURIComponent('Bizmate support request')}`;

export const Route = createFileRoute('/support')({
	component: SupportPage,
	head: () => metadataToHead(createDefaultMeta('Support', 'Get help with your Bizmate account and workspaces')),
});

function SupportPage() {
	return (
		<PageContainer bodyClassName='flex flex-col'>
			<div className='@vsm:py-24 @vlg:px-8 mx-auto w-full max-w-3xl flex-1 px-6 py-16'>
				<p className='text-primary text-base font-semibold'>
					<TranslatedText text='Support' />
				</p>
				<h1 className='@vsm:text-5xl mt-4 text-3xl font-bold tracking-tight text-gray-900'>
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
					className='bg-primary hover:bg-primaryDark focus-visible:outline-primary mt-8 inline-flex w-fit rounded-md px-3.5 py-2.5 text-sm font-semibold text-white shadow-xs focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2'
				>
					<TranslatedText text='Email' /> {supportEmail}
				</a>
			</div>
			<Footer currentRoute='/support' />
		</PageContainer>
	);
}
