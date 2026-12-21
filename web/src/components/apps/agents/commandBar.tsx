import { useNavigate } from '@tanstack/react-router';

import { apps } from '@/components/home/appsList';
import { apiClient } from '@/api/config';
import { queryKeys } from '@/api/queryKeys';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_READ, workspaceKey } from '@/utils/constants';
import { cn } from '@/utils/helpers';
import { ApiResponse, Form, PaginationResponse, Project, Task } from '@/utils/types';
import { WorkspaceMember } from '@/api/generated/contracts';
import { Dialog, DialogPanel } from '@headlessui/react';
import { useQuery } from '@tanstack/react-query';
import ClipboardDocumentListIcon from '@heroicons/react/24/outline/ClipboardDocumentListIcon';
import DocumentTextIcon from '@heroicons/react/24/outline/DocumentTextIcon';
import FolderIcon from '@heroicons/react/24/outline/FolderIcon';
import HomeIcon from '@heroicons/react/24/outline/HomeIcon';
import MagnifyingGlassIcon from '@heroicons/react/24/outline/MagnifyingGlassIcon';
import SparklesIcon from '@heroicons/react/24/outline/SparklesIcon';
import UserIcon from '@heroicons/react/24/outline/UserIcon';
import { FC, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useAgentSurface } from './agentSurfaceProvider';

type CommandItem = {
	key: string;
	label: string;
	group: string;
	icon: FC<{ className?: string }>;
	href?: string;
	ask?: string;
};

// useDebouncedValue keeps keystrokes from firing a content search per character
function useDebouncedValue(value: string, delay = 250) {
	const [debounced, setDebounced] = useState(value);
	useEffect(() => {
		const timer = setTimeout(() => setDebounced(value), delay);
		return () => clearTimeout(timer);
	}, [value, delay]);
	return debounced;
}

export function CommandBar(props: { workspaceId: string }) {
	const { t } = useTranslation();
	const navigate = useNavigate();
	const { hasPermission } = usePermission();
	const { openAgent, canUseAgent } = useAgentSurface();

	const [open, setOpen] = useState(false);
	const [query, setQuery] = useState('');
	const [active, setActive] = useState(0);
	const inputRef = useRef<HTMLInputElement | null>(null);

	useEffect(() => {
		const onKeyDown = (event: KeyboardEvent) => {
			if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
				event.preventDefault();
				setOpen((previous) => !previous);
			}
		};
		window.addEventListener('keydown', onKeyDown);
		return () => window.removeEventListener('keydown', onKeyDown);
	}, []);

	useEffect(() => {
		if (!open) setQuery('');
		setActive(0);
	}, [open, query]);

	useEffect(() => {
		if (open) inputRef.current?.focus();
	}, [open]);

	const navigation = useMemo(() => {
		const items: CommandItem[] = [
			{ key: 'home', label: t('Workspace Home'), group: t('Navigation'), icon: HomeIcon, href: `/app/${props.workspaceId}` },
		];
		for (const app of apps) {
			for (const route of app.routes) {
				if (route.hideInSidebar) continue;
				items.push({
					key: route.link,
					label: route.name,
					group: app.name,
					icon: route.icon,
					href: route.link.replace(workspaceKey, props.workspaceId),
				});
			}
		}
		return items;
	}, [props.workspaceId, t]);

	const visibleNavigation = useMemo(() => {
		const needle = query.trim().toLowerCase();
		return navigation
			.filter((item) => {
				const objectType = apps.flatMap((app) => app.routes).find((route) => route.link === item.key)?.objectType;
				return !objectType || hasPermission(objectType, PERMISSION_READ);
			})
			.filter((item) => !needle || `${item.label} ${item.group}`.toLowerCase().includes(needle))
			.slice(0, 8);
	}, [navigation, query, hasPermission]);

	// content search: the palette finds the user's own records, not just pages
	const searchTerm = useDebouncedValue(query.trim());
	const canSearchContent = open && searchTerm.length >= 2;
	const formsQuery = useQuery({
		queryKey: ['command-search', 'forms', props.workspaceId, searchTerm],
		enabled: canSearchContent && hasPermission('form', PERMISSION_READ),
		queryFn: () =>
			apiClient<ApiResponse<PaginationResponse<Form>>>(`/${props.workspaceId}/forms/all?search=${encodeURIComponent(searchTerm)}&page=1&limit=5`),
	});
	const projectsQuery = useQuery({
		queryKey: ['command-search', 'projects', props.workspaceId, searchTerm],
		enabled: canSearchContent && hasPermission('project', PERMISSION_READ),
		queryFn: () =>
			apiClient<ApiResponse<PaginationResponse<Project>>>(
				`/${props.workspaceId}/projects/all?search=${encodeURIComponent(searchTerm)}&page=1&limit=5`
			),
	});
	const tasksQuery = useQuery({
		queryKey: ['command-search', 'tasks', props.workspaceId, searchTerm],
		enabled: canSearchContent && hasPermission('task', PERMISSION_READ),
		queryFn: () =>
			apiClient<ApiResponse<PaginationResponse<Task>>>(`/${props.workspaceId}/tasks/all?search=${encodeURIComponent(searchTerm)}&page=1&limit=5`),
	});
	const membersQuery = useQuery({
		queryKey: [queryKeys.users, props.workspaceId, 'members'],
		enabled: canSearchContent && hasPermission('user', PERMISSION_READ),
		queryFn: () => apiClient<ApiResponse<WorkspaceMember[]>>(`/auth/${props.workspaceId}/members`),
	});

	const contentItems = useMemo<CommandItem[]>(() => {
		if (!canSearchContent) return [];
		const needle = searchTerm.toLowerCase();
		const result: CommandItem[] = [];
		for (const form of formsQuery.data?.data?.docs ?? []) {
			result.push({
				key: `form-${form.id}`,
				label: form.title,
				group: t('Forms'),
				icon: DocumentTextIcon,
				href: `/app/${props.workspaceId}/forms/${form.id}/designer`,
			});
		}
		for (const project of projectsQuery.data?.data?.docs ?? []) {
			result.push({
				key: `project-${project.id}`,
				label: project.name,
				group: t('Projects'),
				icon: FolderIcon,
				href: `/app/${props.workspaceId}/projects/${project.id}`,
			});
		}
		for (const task of tasksQuery.data?.data?.docs ?? []) {
			result.push({
				key: `task-${task.id}`,
				label: task.title,
				group: t('Tasks'),
				icon: ClipboardDocumentListIcon,
				href: `/app/${props.workspaceId}/tasks?page=1&task=${task.id}`,
			});
		}
		for (const member of (membersQuery.data?.data ?? []).filter((item) => item.name.toLowerCase().includes(needle)).slice(0, 5)) {
			result.push({ key: `member-${member.id}`, label: member.name, group: t('Members'), icon: UserIcon, href: `/app/${props.workspaceId}/hr` });
		}
		return result;
	}, [canSearchContent, searchTerm, formsQuery.data, projectsQuery.data, tasksQuery.data, membersQuery.data, props.workspaceId, t]);

	const items = useMemo<CommandItem[]>(() => {
		const result: CommandItem[] = [];
		const ask = query.trim();
		if (ask && canUseAgent) {
			result.push({ key: 'ask', label: `${t('Ask the agent')}: ${ask}`, group: t('Agent'), icon: SparklesIcon, ask });
		}
		return [...result, ...contentItems, ...visibleNavigation];
	}, [query, canUseAgent, contentItems, visibleNavigation, t]);

	function run(item: CommandItem | undefined) {
		if (!item) return;
		setOpen(false);
		if (item.ask) {
			openAgent(item.ask);
			return;
		}
		if (item.href) navigate({ href: item.href });
	}

	return (
		<>
			<div className='flex items-center'>
				{canUseAgent ? (
					<button
						type='button'
						onClick={() => openAgent()}
						aria-label={t('Ask the agent')}
						className='flex h-10 cursor-pointer items-center gap-2 rounded-md px-2 text-sm text-gray-600 hover:bg-gray-200 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-gray-300'
					>
						<SparklesIcon aria-hidden className='h-5 w-5' />
					</button>
				) : null}
				{/* the accessible name must contain the visible text (axe) */}
				<button
					type='button'
					onClick={() => setOpen(true)}
					aria-label={t('Search or ask')}
					className='flex h-10 cursor-pointer items-center gap-2 rounded-md px-2 text-sm text-gray-600 hover:bg-gray-200 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-gray-300'
				>
					<MagnifyingGlassIcon aria-hidden className='h-5 w-5' />
					<span className='@vsm:inline hidden'>{t('Search')}</span>
				</button>
				<kbd aria-hidden className='@vmd:inline hidden rounded border border-gray-300 bg-gray-50 px-1.5 py-0.5 text-[10px] text-gray-500'>
					⌘K
				</kbd>
			</div>

			<Dialog open={open} onClose={() => setOpen(false)} className='relative z-50'>
				<div className='fixed inset-0 bg-gray-500/50' aria-hidden='true' />
				<div className='fixed inset-0 flex items-start justify-center p-3 pt-[10vh]'>
					<DialogPanel className='w-full max-w-xl overflow-hidden rounded-xl bg-white shadow-2xl ring-1 ring-black/5'>
						<div className='flex items-center gap-2 border-b px-3'>
							<MagnifyingGlassIcon aria-hidden className='h-5 w-5 text-gray-400' />
							<input
								ref={inputRef}
								value={query}
								onChange={(event) => setQuery(event.target.value)}
								onKeyDown={(event) => {
									if (event.key === 'ArrowDown') {
										event.preventDefault();
										setActive((previous) => Math.min(previous + 1, items.length - 1));
									} else if (event.key === 'ArrowUp') {
										event.preventDefault();
										setActive((previous) => Math.max(previous - 1, 0));
									} else if (event.key === 'Enter') {
										event.preventDefault();
										run(items[active]);
									}
								}}
								placeholder={t('Search or ask')}
								aria-label={t('Search or ask')}
								className='h-12 w-full bg-transparent text-sm outline-none placeholder:text-gray-400'
							/>
							<kbd className='rounded border border-gray-300 bg-gray-50 px-1.5 py-0.5 text-[10px] text-gray-500'>ESC</kbd>
						</div>

						<ul aria-label={t('Command results')} className='max-h-80 overflow-y-auto p-2'>
							{items.length === 0 ? <li className='px-3 py-6 text-center text-sm text-gray-500'>{t('No results')}</li> : null}
							{items.map((item, index) => (
								<li key={item.key}>
									<button
										type='button'
										onMouseEnter={() => setActive(index)}
										onClick={() => run(item)}
										className={cn(
											'flex w-full cursor-pointer items-center gap-3 rounded-lg px-3 py-2 text-start text-sm',
											index === active ? 'bg-gray-100' : 'hover:bg-gray-50'
										)}
									>
										<item.icon className='h-5 w-5 text-gray-500' />
										<span className='flex-1 truncate'>{item.label}</span>
										<span className='text-xs text-gray-400'>{item.group}</span>
									</button>
								</li>
							))}
						</ul>
					</DialogPanel>
				</div>
			</Dialog>
		</>
	);
}
