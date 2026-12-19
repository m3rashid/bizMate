'use client';

import { useTranslation } from 'react-i18next';
import { diffEntries, humanizeKey } from './diffEntries';

// renders the reviewable change stored with an action: the operation, target and proposed fields
export function DiffView(props: { diff: Record<string, unknown> | undefined }) {
	const { t } = useTranslation();
	const diff = props.diff ?? {};
	const after = diff.after as Record<string, unknown> | undefined;
	const operation = String(diff.operation ?? '');
	const objectType = String(diff.object_type ?? '');
	const entries = diffEntries(after);

	return (
		<div className='mt-2 text-xs'>
			<p className='font-medium text-gray-700'>
				{t('Proposed change')}: {operation} {objectType}
			</p>
			{entries.length > 0 ? (
				// a max-content key column keeps values at the left edge instead of a fixed gutter
				<dl dir='ltr' className='mt-2 grid grid-cols-[max-content_minmax(0,1fr)] items-start gap-x-2 gap-y-1'>
					{entries.map(({ key, value }) => (
						<div key={key} className='contents'>
							<dt className='text-gray-500'>{humanizeKey(key)}</dt>
							<dd className='flex min-w-0 gap-2 rounded bg-emerald-50/60 px-1 text-gray-800'>
								<span aria-hidden className='shrink-0 text-emerald-700'>
									+
								</span>
								<span className='min-w-0 break-words'>
									<DiffValue value={value} />
								</span>
							</dd>
						</div>
					))}
				</dl>
			) : (
				<p className='mt-2 text-gray-500'>{t('No field details for this change')}</p>
			)}
		</div>
	);
}

// DiffValue renders nested values instead of JSON without any indentation: scalar lists run inline,
// objects stack one shallow key-value line per field, so deep form bodies keep the full width
function DiffValue(props: { value: unknown }) {
	const { value } = props;
	if (value === null || value === undefined || value === '') return <span className='text-gray-400'>-</span>;
	if (typeof value === 'boolean') return <>{value ? 'Yes' : 'No'}</>;
	if (Array.isArray(value)) {
		if (value.length === 0) return <span className='text-gray-400'>-</span>;
		if (value.every((item) => item === null || typeof item !== 'object')) {
			return <>{value.map((item) => stringifyScalar(item)).join(' · ')}</>;
		}
		return (
			<span className='flex flex-col gap-0.5'>
				{value.map((item, index) => (
					<span key={index} className='flex gap-1'>
						<span aria-hidden className='shrink-0 text-gray-400'>
							•
						</span>
						<span className='min-w-0'>
							<DiffValue value={item} />
						</span>
					</span>
				))}
			</span>
		);
	}
	if (typeof value === 'object') {
		const entries = Object.entries(value as Record<string, unknown>);
		if (entries.length === 0) return <span className='text-gray-400'>-</span>;
		return (
			<span className='flex flex-col gap-0.5'>
				{entries.map(([key, child]) => (
					<span key={key} className='flex flex-wrap items-baseline gap-x-1.5'>
						<span className='shrink-0 text-gray-500'>{humanizeKey(key)}:</span>
						<span className='min-w-0 break-words'>
							<DiffValue value={child} />
						</span>
					</span>
				))}
			</span>
		);
	}
	return <>{String(value)}</>;
}

function stringifyScalar(value: unknown): string {
	if (value === null || value === undefined || value === '') return '-';
	if (typeof value === 'boolean') return value ? 'Yes' : 'No';
	return String(value);
}
