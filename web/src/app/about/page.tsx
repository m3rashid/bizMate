import { HeroSection } from './components/hero';
import { VisionMissionSection } from './components/visionMission';
import { Footer } from '@/components/home/footer';
import { PageContainer } from '@/components/pageContainer';
import { createDefaultMeta } from '@/utils/helpers';
import { Metadata } from 'next';

const teamImage =
	'https://images.unsplash.com/photo-1529156069898-49953e39b3ac?ixlib=rb-4.0.3&ixid=MnwxMjA3fDB8MHxwaG90by1wYWdlfHx8fGVufDB8fHx8&auto=format&fit=crop&w=2832&q=80';

export default function AboutPage() {
	return (
		<PageContainer bodyClassName='p-0 sm:p-0 hide-scrollbar isolate'>
			<HeroSection />
			<VisionMissionSection />

			<div className='mt-16 sm:mt-24 xl:mx-auto xl:max-w-7xl xl:px-8'>
				{/* eslint-disable-next-line @next/next/no-img-element */}
				<img alt='' src={teamImage} className='aspect-[5/2] w-full object-cover xl:rounded-3xl' />
			</div>

			<Footer currentRoute='/about' />
		</PageContainer>
	);
}

export const metadata: Metadata = createDefaultMeta('About');
