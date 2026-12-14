'use client';

import { Input } from '@/components/lib/input';
import { useFormDesigner } from '@/hooks/formDesigner';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { FormAnswers, groupIntoPages, isElementRequired, isElementVisible, nextPageIndex, resolvePageIndex } from './logic';
import { LogicField, LogicSelect, logicFields } from './logicEditor';

function SampleInput(props: { field: LogicField; value: unknown; onChange: (value: unknown) => void }) {
	const { t } = useTranslation();
	const { field, value, onChange } = props;
	if (field.kind === 'select' || field.kind === 'boolean') {
		const options =
			field.kind === 'boolean'
				? [
						{ value: 'true', label: t('true') },
						{ value: 'false', label: t('false') },
					]
				: field.options;
		return (
			<LogicSelect
				name={`sample-${field.name}`}
				label={field.label}
				value={String(value ?? '')}
				options={[{ value: '', label: t('No answer') }, ...options]}
				onChange={(next) => onChange(field.kind === 'boolean' ? (next === '' ? '' : next === 'true') : next)}
			/>
		);
	}
	return (
		<Input
			name={`sample-${field.name}`}
			label={field.label}
			type={field.kind === 'number' ? 'number' : field.kind === 'date' ? 'date' : 'text'}
			placeholder={field.kind === 'multi' ? t('Comma separated values') : undefined}
			value={Array.isArray(value) ? value.join(', ') : String(value ?? '')}
			onChange={(e) => {
				const text = e.target.value;
				if (field.kind === 'number') onChange(text === '' ? '' : Number(text));
				else if (field.kind === 'multi')
					onChange(
						text
							.split(',')
							.map((item) => item.trim())
							.filter(Boolean)
					);
				else onChange(text);
			}}
		/>
	);
}

// LogicPreview walks the form with sample answers and shows which pages and
// elements a respondent with those answers would see.
export function LogicPreview() {
	const { t } = useTranslation();
	const { formBody } = useFormDesigner();
	const [sample, setSample] = useState<FormAnswers>({});
	const fields = useMemo(() => logicFields(formBody), [formBody]);
	const pages = useMemo(() => groupIntoPages(formBody), [formBody]);

	const path: number[] = [];
	const seen = new Set<number>();
	let ended = false;
	let page = resolvePageIndex(pages, 0, sample);
	while (true) {
		if (page < 0) {
			ended = true;
			break;
		}
		if (seen.has(page)) break;
		seen.add(page);
		path.push(page);
		const next = nextPageIndex(pages, page, sample);
		if (next === -1) {
			ended = true;
			break;
		}
		if (next === page) break;
		page = next;
	}

	return (
		<details className='mt-4 w-full max-w-[650px] rounded-md border border-gray-200 bg-white px-3 py-2'>
			<summary className='cursor-pointer text-sm font-medium text-gray-700 select-none'>{t('Logic preview')}</summary>
			<div className='mt-3 flex flex-col gap-4'>
				{fields.length > 0 ? (
					<div className='grid grid-cols-1 gap-2 sm:grid-cols-2'>
						{fields.map((field) => (
							<SampleInput
								key={field.name}
								field={field}
								value={sample[field.name]}
								onChange={(value) => setSample((prev) => ({ ...prev, [field.name]: value }))}
							/>
						))}
					</div>
				) : (
					<p className='text-xs text-gray-500'>{t('Add fields to preview the form path')}</p>
				)}

				<ol className='flex flex-col gap-2'>
					{pages.map((formPage, index) => {
						const visited = path.includes(index);
						return (
							<li key={index} className={`rounded-md border p-2 ${visited ? 'border-primary/40 bg-primary/5' : 'border-gray-200 opacity-50'}`}>
								<p className='text-xs font-semibold text-gray-700'>
									{t('Page {{page}}', { page: index + 1 })} · {visited ? t('visited') : t('skipped')}
								</p>
								<ul className='mt-1 flex flex-col gap-0.5'>
									{formPage.elements
										.filter((element) => element.props?.name)
										.map((element) => {
											const visible = isElementVisible(element, sample);
											const required = isElementRequired(element, sample);
											return (
												<li key={element.id} className={`text-xs ${visible ? 'text-gray-700' : 'text-disabled line-through'}`}>
													{String(element.props.label || element.props.name)} · {visible ? t('shown') : t('hidden')}
													{required ? ` · ${t('required')}` : ''}
												</li>
											);
										})}
								</ul>
							</li>
						);
					})}
				</ol>
				{ended ? <p className='text-xs font-medium text-gray-700'>{t('The form ends on this path')}</p> : null}
			</div>
		</details>
	);
}
