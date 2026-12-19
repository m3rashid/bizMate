import { HeroSection } from '@/views/about/components/hero';
import { VisionMissionSection } from '@/views/about/components/visionMission';
import { Footer } from '@/components/home/footer';
import { PageContainer } from '@/components/pageContainer';
import { metadataToHead } from '@/compat/metadata';
import { createDefaultMeta } from '@/utils/helpers';
import { createFileRoute } from '@tanstack/react-router';

const teamImage =
	'https://images.unsplash.com/photo-1529156069898-49953e39b3ac?ixlib=rb-4.0.3&ixid=MnwxMjA3fDB8MHxwaG90by1wYWdlfHx8fGVufDB8fHx8&auto=format&fit=crop&w=2832&q=80';

export const Route = createFileRoute('/about')({
	component: AboutPage,
	head: () => metadataToHead(createDefaultMeta('About')),
});

function AboutPage() {
	return (
		<PageContainer bodyClassName='p-0 @vsm:p-0 hide-scrollbar isolate'>
			<HeroSection />
			<VisionMissionSection />

			<div className='@vsm:mt-24 @vxl:mx-auto @vxl:max-w-7xl @vxl:px-8 mt-16'>
				<img alt='' src={teamImage} className='@vxl:rounded-3xl aspect-[5/2] w-full object-cover' />
			</div>

			<Footer currentRoute='/about' />
		</PageContainer>
	);
}
