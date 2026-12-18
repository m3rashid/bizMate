'use client';

import type { ChartType } from '@/components/apps/forms/designer/analyticsCard';
import type { Analysis } from '@/api/forms/types';
import type { FormAnalyticsSummary } from '@/api/forms/client';
import { FormAnalyticsSummaryCards } from '@/components/apps/forms/designer/analyticsSummary';
import { Modal } from '@/components/lib/modal';
import dynamic from '@/compat/dynamic';
import { useState } from 'react';

const AnalyticsCard = dynamic(() => import('@/components/apps/forms/designer/analyticsCard').then((mod) => mod.AnalyticsCard), {
	ssr: false,
	loading: () => <div className='h-96' />,
});

export function FormAnalyticsGraphs(props: { analysis: Analysis[]; summary?: FormAnalyticsSummary }) {
	const [detailAnalytic, setDetailAnalytic] = useState<{ analysis: Analysis; chartType: ChartType } | null>(null);

	return (
		<>
			<Modal title={detailAnalytic?.analysis.label} open={!!detailAnalytic} setOpen={() => setDetailAnalytic(null)}>
				<div className='p-4'>
					{detailAnalytic ? (
						<AnalyticsCard defaultChartType={detailAnalytic.chartType} analytics={detailAnalytic?.analysis} position='modal' />
					) : null}
				</div>
			</Modal>

			{props.summary ? <FormAnalyticsSummaryCards summary={props.summary} /> : null}

			<div className='flex flex-wrap items-stretch gap-4'>
				{props.analysis.map((dataPoint) => {
					return (
						<div
							key={dataPoint.name}
							className='hover:border-primary @vsm:max-w-xs @vmd:max-w-md min-h-64 w-full rounded-md border-2 border-white bg-white p-2 shadow-xs select-none'
						>
							<AnalyticsCard position='card' analytics={dataPoint} maximize={(chartType: ChartType) => setDetailAnalytic({ chartType, analysis: dataPoint })} />
						</div>
					);
				})}
			</div>
		</>
	);
}
