'use client';

import { NotFound } from '@/components/lib/notFound';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { cn } from '@/utils/helpers';
import { ButtonHTMLAttributes, FC, PropsWithChildren, ReactNode } from 'react';

// one pill control for every filter/tab row, so styling and ARIA stay identical
export function PillGroup(props: PropsWithChildren<{ className?: string; label?: string }>) {
	return (
		<div role='group' aria-label={props.label} className={cn('flex flex-wrap items-center gap-2', props.className)}>
			{props.children}
		</div>
	);
}

export function PillButton({ active, className, type, ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { active?: boolean }) {
	return (
		<button
			{...props}
			type={type ?? 'button'}
			aria-pressed={active}
			className={cn(
				'rounded-full px-3 py-1 text-sm font-medium focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-not-allowed disabled:opacity-60',
				active ? 'bg-primary text-white' : 'hover:bg-primaryLight hover:text-black',
				className
			)}
		/>
	);
}

export type Tab<T> = {
	id: string;
	label?: ReactNode;
	Component: FC<any>;
	componentProps?: T;
};

export type TabProps<T> = {
	tabs: Tab<T>[];
	rootClassName?: string;
	tabClassName?: string;
	selectedTab: string;
	setSelectedTab: (tabId: string) => void;
};

export function Tabs<T = any>(props: TabProps<T>) {
	const currentTab = props.tabs.find((tab) => tab?.id === props.selectedTab);

	function SelectRender({ tab }: { tab: Tab<T> }) {
		return <span className='w-full'>{tab.label ?? tab.id}</span>;
	}

	if (props.tabs.length === 0) return null;
	return (
		<div className={cn('flex flex-col items-center', props.rootClassName)}>
			<div className='@vsm:hidden mb-4 flex min-w-full items-center justify-center'>
				<SingleSelectInput
					className='w-full'
					value={props.selectedTab}
					default={props.selectedTab}
					onChange={props.setSelectedTab}
					options={props.tabs.map((tab) => ({ value: tab.id, label: tab.label || tab.id }))}
					render={({ option }) => <SelectRender tab={props.tabs.find((tab) => tab.id === option?.value) || props.tabs[0]} />}
				/>
			</div>

			<PillGroup className={cn('mb-4 hidden w-full @vsm:flex', props.tabClassName)}>
				{props.tabs.map((tab) => (
					<PillButton key={tab.id} active={tab.id === props.selectedTab} onClick={() => props.setSelectedTab(tab.id)}>
						{tab.label ?? tab.id}
					</PillButton>
				))}
			</PillGroup>

			<div className='w-full'>{props.selectedTab ? currentTab ? <currentTab.Component {...currentTab.componentProps} /> : <NotFound /> : null}</div>
		</div>
	);
}
