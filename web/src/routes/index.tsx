import { FeaturesShort } from '@/app/(home)/components/featuresShort';
import { Hero } from '@/app/(home)/components/hero';
import { Footer } from '@/components/home/footer';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

export const Route = createFileRoute('/')({
	component: HomePage,
	head: () => metadataToHead(createDefaultMeta('Home')),
});

function HomePage() {
	return (
		<PageContainer bodyClassName='p-0 @vsm:p-0 hide-scrollbar'>
			<Hero />
			<FeaturesShort />
			<Footer currentRoute='/' />
		</PageContainer>
	);
}
