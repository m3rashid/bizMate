import { TranslatedText } from '@/translations/translatedText';
import { cn } from '@/utils/helpers';
import Link from '@/components/lib/link';

const tabs = [
	{ id: 'designer', label: 'Designer' },
	{ id: 'preview', label: 'Preview' },
	{ id: 'responses', label: 'Responses' },
	{ id: 'analytics', label: 'Analytics' },
] as const;

export function FormNav(props: { workspaceId: string; formId: string; active: (typeof tabs)[number]['id']; className?: string }) {
	const base = `/app/${props.workspaceId}/forms/${props.formId}`;
	return (
		<div className={cn('flex w-full flex-wrap items-center justify-between gap-2', props.className)}>
			<Link
				href={`/app/${props.workspaceId}/forms`}
				className='inline-flex items-center justify-center rounded-md border border-gray-300 bg-white px-3 py-1.5 text-sm font-semibold text-gray-700 shadow-xs hover:bg-gray-50 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-gray-200'
			>
				<TranslatedText text='Back to Forms' />
			</Link>
			<nav aria-label='Form pages' className='flex flex-wrap items-center gap-2'>
				{tabs.map((tab) => (
					<Link
						key={tab.id}
						href={`${base}/${tab.id}`}
						aria-current={props.active === tab.id ? 'page' : undefined}
						className={cn(
							'rounded-full px-3 py-1 text-sm font-medium',
							props.active === tab.id ? 'bg-primary text-white' : 'hover:bg-primaryLight hover:text-black'
						)}
					>
						<TranslatedText text={tab.label} />
					</Link>
				))}
			</nav>
		</div>
	);
}
