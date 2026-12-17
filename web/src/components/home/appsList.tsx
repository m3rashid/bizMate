import { workspaceKey } from '@/utils/constants';
import { PermissionObjectType } from '@/utils/types';
import ArrowPathIcon from '@heroicons/react/24/outline/ArrowPathIcon';
import CogIcon from '@heroicons/react/24/outline/CogIcon';
import EnvelopeOpenIcon from '@heroicons/react/24/outline/EnvelopeOpenIcon';
import ListBulletIcon from '@heroicons/react/24/outline/ListBulletIcon';
import PresentationChartLineIcon from '@heroicons/react/24/outline/PresentationChartLineIcon';
import ShieldCheckIcon from '@heroicons/react/24/outline/ShieldCheckIcon';
import ShieldExclamationIcon from '@heroicons/react/24/outline/ShieldExclamationIcon';
import UsersIcon from '@heroicons/react/24/outline/UsersIcon';
import ClipboardDocumentCheckIcon from '@heroicons/react/24/outline/ClipboardDocumentCheckIcon';
import FolderIcon from '@heroicons/react/24/outline/FolderIcon';
import BoltIcon from '@heroicons/react/24/outline/BoltIcon';
import InboxIcon from '@heroicons/react/24/outline/InboxIcon';
import ChartBarIcon from '@heroicons/react/24/outline/ChartBarIcon';
import LinkIcon from '@heroicons/react/24/outline/LinkIcon';
import { FC } from 'react';

export type Route = {
	name: string;
	icon: FC<any>;
	link: string;
	description: string;
	hideInSidebar: boolean;
	objectType?: PermissionObjectType;
};

export type App = {
	name: string;
	routes: Route[];
	description: string;
};

export const apps: App[] = [
	{
		name: 'Tasks',
		description: 'Plan, track and finish the work of your team',
		routes: [
			{
				name: 'Tasks',
				objectType: 'task',
				icon: ClipboardDocumentCheckIcon,
				hideInSidebar: false,
				description: 'Manage tasks and projects',
				link: `/app/${workspaceKey}/tasks?page=1`,
			},
			{
				name: 'Projects',
				objectType: 'project',
				icon: FolderIcon,
				hideInSidebar: false,
				description: 'Group tasks into projects',
				link: `/app/${workspaceKey}/projects?page=1`,
			},
		],
	},
	{
		name: 'Forms',
		description: 'Create, publish, and get analytics for your forms',
		routes: [
			{
				name: 'Forms',
				objectType: 'form',
				icon: ListBulletIcon,
				hideInSidebar: false,
				description: 'Manage all forms',
				link: `/app/${workspaceKey}/forms?page=1`,
			},
		],
	},
	{
		name: 'Calendar',
		description: "Manage your workspace's calendar",
		routes: [
			{
				name: 'Calendar',
				hideInSidebar: false,
				objectType: 'calendar_event',
				icon: PresentationChartLineIcon,
				description: 'Manage your workspace calendar',
				link: `/app/${workspaceKey}/calendar`,
			},
		],
	},
	{
		name: 'Human Resources',
		description: "Manage your workspace's HR",
		routes: [
			{
				name: 'Users',
				icon: UsersIcon,
				objectType: 'user',
				hideInSidebar: false,
				link: `/app/${workspaceKey}/hr?tab=users&page=1`,
				description: "Manage users' details",
			},
			{
				name: 'Roles',
				objectType: 'role',
				hideInSidebar: false,
				icon: ShieldCheckIcon,
				description: 'Manage roles and permissions',
				link: `/app/${workspaceKey}/hr?tab=roles&page=1`,
			},
			{
				hideInSidebar: false,
				icon: EnvelopeOpenIcon,
				name: 'Workspace Invitations',
				objectType: 'workspace_invite',
				description: 'Manage workspace invitations',
				link: `/app/${workspaceKey}/hr?tab=invitations`,
			},
		],
	},
	{
		name: 'Workflows',
		description: 'Automate work across your workspace',
		routes: [
			{
				name: 'Workflows',
				objectType: 'workflow',
				icon: BoltIcon,
				hideInSidebar: false,
				description: 'Build and run automations',
				link: `/app/${workspaceKey}/workflows?page=1`,
			},
		],
	},
	{
		name: 'Agent',
		description: 'Your AI workspace agent and its connections',
		routes: [
			{
				name: 'Approvals',
				objectType: 'agent',
				icon: InboxIcon,
				hideInSidebar: false,
				description: 'Review actions the agent wants to take',
				link: `/app/${workspaceKey}/approvals`,
			},
			{
				name: 'Usage',
				objectType: 'agent',
				icon: ChartBarIcon,
				hideInSidebar: false,
				description: 'Agent budget and usage',
				link: `/app/${workspaceKey}/usage`,
			},
			{
				name: 'Connections',
				objectType: 'agent',
				icon: LinkIcon,
				hideInSidebar: false,
				description: 'External agents connected to this workspace',
				link: `/app/${workspaceKey}/connections`,
			},
		],
	},
	{
		name: 'Admin',
		description: 'Admin controls for the workspace',
		routes: [
			{
				hideInSidebar: false,
				icon: ShieldExclamationIcon,
				objectType: 'activity',
				name: 'Workspace Activity',
				description: 'View workspace activity',
				link: `/app/${workspaceKey}/admin?tab=activity`,
			},
			{
				hideInSidebar: false,
				icon: CogIcon,
				objectType: 'workspace',
				name: 'Workspace Settings',
				description: 'Manage this workspace',
				link: `/app/${workspaceKey}/admin?tab=workspace`,
			},
		],
	},
];

export const sideApp: App = {
	name: 'Platform',
	description: 'About the platform',
	routes: [
		{
			name: 'About',
			icon: CogIcon,
			link: '/about',
			hideInSidebar: false,
			description: 'About the platform',
		},
		{
			name: 'Changelogs',
			icon: ArrowPathIcon,
			link: '/changelogs',
			hideInSidebar: false,
			description: "What's new on the platform",
		},
	],
};

export const flattenedRoutes = [...apps, sideApp].reduce<Array<Route>>((acc, app) => [...acc, ...app.routes], []);
