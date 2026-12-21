import { searchParamsFromSearch } from '@/utils/helpers';
import { useSearch } from '@tanstack/react-router';

import { ActivityTab } from './activity';
import { AgentsSettingsTab } from './agents';
import { WorkspaceSettingsTab } from './workspaceSettings';
import { Tab, Tabs } from '@/components/lib/tabs';
import { useSearchParamsState } from '@/hooks/helpers';
import { useMemo } from 'react';
import { useTranslation } from 'react-i18next';

export function AdminTabs(props: { currentUserId: string; workspaceId: string }) {
	const { t } = useTranslation();
	const params = searchParamsFromSearch(useSearch({ strict: false }));

	const tabList: Tab<any>[] = useMemo(
		() => [
			{
				id: 'activity',
				label: t('Workspace Activity'),
				Component: ActivityTab,
				componentProps: { workspaceId: props.workspaceId },
			},
			{
				id: 'workspace',
				label: t('Workspace Settings'),
				Component: WorkspaceSettingsTab,
				componentProps: { workspaceId: props.workspaceId, currentUserId: props.currentUserId },
			},
			{
				id: 'agents',
				label: t('Agents'),
				Component: AgentsSettingsTab,
				componentProps: { workspaceId: props.workspaceId, currentUserId: props.currentUserId },
			},
		],
		// eslint-disable-next-line react-hooks/exhaustive-deps
		[t]
	);

	const getInitialTabId = () => {
		const tabId = params.get('tab');
		if (tabId && tabList.find((tab) => tab.id === tabId)) return tabId;
		return tabList[0].id;
	};

	const [currentTab, setCurrentTab] = useSearchParamsState('tab', getInitialTabId());
	const selectedTab = tabList.some((tab) => tab.id === currentTab) ? currentTab : tabList[0].id;

	return <Tabs tabs={tabList} selectedTab={selectedTab} setSelectedTab={setCurrentTab} />;
}
