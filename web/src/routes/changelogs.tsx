import { changelogs } from '@/views/changelogs/components/data';
import { ChangelogItem } from '@/views/changelogs/components/item';
import { Footer } from '@/components/home/footer';
import { FeedSequence } from '@/components/lib/feedSequence';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { TranslatedText } from '@/translations/translatedText';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/changelogs')({
	component: ChangelogsPage,
	head: () => metadataToHead(createDefaultMeta('Changelogs', 'Changelogs of Bizmate')),
});

function ChangelogsPage() {
	return (
		<PageContainer bodyClassName='flex items-center flex-col'>
			<FeedSequence
				items={changelogs}
				itemRender={ChangelogItem}
				title={
					<h1 className='mb-8 text-2xl font-semibold'>
						<TranslatedText text='Changelogs' />
					</h1>
				}
			/>
			<Footer currentRoute='/changelogs' />
		</PageContainer>
	);
}
