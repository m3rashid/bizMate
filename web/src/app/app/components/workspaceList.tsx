'use client';

import { WorkspaceCard } from './chooseWorkspace';
import { useGetWorkspaceListQuery } from '@/api/workspaces/client';
import { PingLoader } from '@/components/lib/loaders';
import { toast } from 'sonner';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';

export function WorkspaceList() {
	const { t } = useTranslation();
	const { data, isLoading } = useGetWorkspaceListQuery();

	// a side effect belongs in an effect, not in render (which can run twice
	// and be discarded)
	const missingData = !isLoading && !data;
	useEffect(() => {
		if (missingData) toast.error(t('Could not get workspaces'));
	}, [missingData, t]);

	if (isLoading) {
		return (
			<div className='flex h-52 w-52 items-center justify-center select-none'>
				<PingLoader className='mt-8 h-12 w-12 border-8' />
			</div>
		);
	}

	if (!data) {
		return null;
	}

	return (
		<>
			{data?.data.map((workspace) => (
				<WorkspaceCard key={workspace.id} {...workspace} />
			))}
		</>
	);
}
