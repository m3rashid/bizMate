'use client';

import { useTranslation } from 'react-i18next';

// DiffView renders the reviewable change stored with an action: the operation,
// the target and the proposed fields.
export function DiffView(props: { diff: Record<string, unknown> | undefined }) {
	const { t } = useTranslation();
	const diff = props.diff ?? {};
	const after = diff.after as Record<string, unknown> | undefined;
	const operation = String(diff.operation ?? '');
	const objectType = String(diff.object_type ?? '');

	return (
		<div className='mt-2 text-xs'>
			<p className='font-medium text-gray-700'>
				{t('Proposed change')}: {operation} {objectType}
			</p>
			{after && typeof after === 'object' && !Array.isArray(after) ? (
				<dl dir='ltr' className='mt-2 grid grid-cols-1 gap-1 font-mono'>
					{Object.entries(after).map(([key, value]) => (
						<div key={key} className='flex gap-2 rounded bg-emerald-50/60 px-1'>
							<span aria-hidden className='shrink-0 text-emerald-700'>
								+
							</span>
							<dt className='w-32 shrink-0 text-gray-500'>{key}</dt>
							<dd className='min-w-0 break-words text-gray-800'>
								{value === null || value === undefined ? '-' : typeof value === 'object' ? JSON.stringify(value) : String(value)}
							</dd>
						</div>
					))}
				</dl>
			) : (
				<pre dir='ltr' className='mt-2 overflow-auto rounded bg-white p-2 font-mono text-[11px] text-gray-700'>
					{JSON.stringify(diff, null, 2)}
				</pre>
			)}
		</div>
	);
}
