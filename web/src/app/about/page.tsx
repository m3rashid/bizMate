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
		<PageContainer bodyClassName='p-0 @vsm:p-0 hide-scrollbar isolate'>
			<HeroSection />
			<VisionMissionSection />

			<div className='@vsm:mt-24 @vxl:mx-auto @vxl:max-w-7xl @vxl:px-8 mt-16'>
				{/* eslint-disable-next-line @next/next/no-img-element */}
				<img alt='' src={teamImage} className='@vxl:rounded-3xl aspect-[5/2] w-full object-cover' />
			</div>

			<Footer currentRoute='/about' />
		</PageContainer>
	);
}

export const metadata: Metadata = createDefaultMeta('About');
