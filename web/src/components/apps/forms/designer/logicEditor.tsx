'use client';

import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { FormElementType } from '@/components/apps/forms/renderer/types';
import {
	flattenFormBody,
	FormLogic,
	LogicCondition,
	LogicConditionSet,
	LogicGroup,
	LogicOperator,
	LogicIssue,
	logicOperators,
	operatorsWithoutValue,
} from './logic';
import PlusIcon from '@heroicons/react/24/outline/PlusIcon';
import TrashIcon from '@heroicons/react/24/outline/TrashIcon';
import { useTranslation } from 'react-i18next';

export type LogicField = {
	name: string;
	label: string;
	kind: 'text' | 'number' | 'date' | 'boolean' | 'select' | 'multi';
	options: { value: string; label: string }[];
};

function optionList(raw: unknown): { value: string; label: string }[] {
	if (!Array.isArray(raw)) return [];
	return raw.map((option) => {
		if (typeof option === 'string') return { value: option, label: option };
		const item = option as { value?: string; label?: string; name?: string };
		const value = String(item.value ?? item.name ?? '');
		return { value, label: String(item.label ?? value) };
	});
}

// logicFields describes every answerable field so condition values can adapt
// to the field they compare with.
export function logicFields(formBody: FormElementType[], excludeId?: string): LogicField[] {
	return flattenFormBody(formBody)
		.filter((element) => element.id !== excludeId && element.props?.name)
		.map((element) => {
			const label = String(element.props?.label || element.props?.name);
			const options = optionList(element.props?.options);
			switch (element.name) {
				case 'numberInput':
				case 'ratingInput':
					return { name: String(element.props.name), label, kind: 'number', options };
				case 'dateInput':
					return { name: String(element.props.name), label, kind: 'date', options };
				case 'togglerInput':
					return { name: String(element.props.name), label, kind: 'boolean', options };
				case 'singleSelectInput':
				case 'radioInput':
					return { name: String(element.props.name), label, kind: 'select', options };
				case 'multiSelectInput':
					return { name: String(element.props.name), label, kind: 'multi', options };
				default:
					return { name: String(element.props.name), label, kind: 'text', options };
			}
		});
}

export function operatorLabel(t: (key: string) => string, operator: LogicOperator): string {
	return t(
		{
			equals: 'equals',
			not_equals: 'does not equal',
			contains: 'contains',
			not_contains: 'does not contain',
			starts_with: 'starts with',
			ends_with: 'ends with',
			gt: 'is greater than',
			gte: 'is greater than or equal to',
			lt: 'is less than',
			lte: 'is less than or equal to',
			in: 'is one of',
			exists: 'has an answer',
			not_exists: 'has no answer',
			is_empty: 'is empty',
		}[operator]
	);
}

// LogicSelect is a native select: the listbox widget's nested state updates
// loop when several editors share a page, and a plain select has no state.
export function LogicSelect(props: {
	name?: string;
	label: string;
	value: string;
	options: { value: string; label: string }[];
	onChange: (value: string) => void;
}) {
	return (
		<div className='flex min-w-0 flex-col gap-1'>
			<label htmlFor={props.name} className='block text-sm leading-6 font-medium text-gray-900'>
				{props.label}
			</label>
			<select
				id={props.name}
				name={props.name}
				value={props.value}
				onChange={(event) => props.onChange(event.target.value)}
				className='focus:ring-primary min-h-9 w-full rounded-md bg-white py-1.5 ps-3 pe-8 text-start text-sm text-gray-900 shadow-xs ring-1 ring-gray-300 ring-inset focus:ring-2 focus:outline-hidden'
			>
				{props.options.map((option) => (
					<option key={option.value} value={option.value}>
						{option.label}
					</option>
				))}
			</select>
		</div>
	);
}

const emptyCondition: LogicCondition = { field: '', operator: 'equals', value: '' };
export const emptyConditionSet = (): LogicConditionSet => ({ match: 'all', groups: [{ match: 'all', conditions: [{ ...emptyCondition }] }] });

function conditionCount(set: LogicConditionSet): number {
	return (set.groups ?? []).reduce((total, group) => total + (group.conditions?.length ?? 0), 0);
}

function ValueInput(props: { name: string; condition: LogicCondition; field?: LogicField; onChange: (condition: LogicCondition) => void }) {
	const { t } = useTranslation();
	const { name, condition, field, onChange } = props;
	if (operatorsWithoutValue.includes(condition.operator)) {
		return <div className='text-disabled pb-2 text-sm'>{t('No value needed')}</div>;
	}
	if (condition.operator === 'in') {
		return (
			<Input
				name={name}
				label={t('Values (comma separated)')}
				value={Array.isArray(condition.value) ? condition.value.join(', ') : String(condition.value ?? '')}
				onChange={(e) =>
					onChange({
						...condition,
						value: e.target.value
							.split(',')
							.map((item) => item.trim())
							.filter(Boolean),
					})
				}
			/>
		);
	}
	if (field?.kind === 'select' || field?.kind === 'multi') {
		return (
			<LogicSelect
				name={name}
				label={t('Value')}
				value={String(condition.value ?? '')}
				options={field.options}
				onChange={(value) => onChange({ ...condition, value })}
			/>
		);
	}
	if (field?.kind === 'boolean') {
		return (
			<LogicSelect
				name={name}
				label={t('Value')}
				value={condition.value === true ? 'true' : condition.value === false ? 'false' : String(condition.value ?? '')}
				options={[
					{ value: 'true', label: t('true') },
					{ value: 'false', label: t('false') },
				]}
				onChange={(value) => onChange({ ...condition, value: value === 'true' })}
			/>
		);
	}
	return (
		<Input
			name={name}
			label={t('Value')}
			type={field?.kind === 'number' ? 'number' : field?.kind === 'date' ? 'date' : 'text'}
			value={String(condition.value ?? '')}
			onChange={(e) =>
				onChange({
					...condition,
					value: field?.kind === 'number' ? (e.target.value === '' ? '' : Number(e.target.value)) : e.target.value,
				})
			}
		/>
	);
}

export function ConditionSetEditor(props: { value?: LogicConditionSet; onChange: (value: LogicConditionSet) => void; fields: LogicField[] }) {
	const { t } = useTranslation();
	const set: LogicConditionSet = props.value ?? { match: 'all', groups: [] };
	const groups = set.groups ?? [];

	function updateGroup(index: number, group: LogicGroup) {
		props.onChange({ ...set, groups: groups.map((item, i) => (i === index ? group : item)) });
	}

	function updateCondition(groupIndex: number, conditionIndex: number, condition: LogicCondition) {
		const group = groups[groupIndex];
		updateGroup(groupIndex, { ...group, conditions: group.conditions.map((item, i) => (i === conditionIndex ? condition : item)) });
	}

	return (
		<div className='flex flex-col gap-2'>
			{groups.length > 1 ? (
				<LogicSelect
					name='match'
					label={t('Match groups')}
					value={set.match}
					options={[
						{ value: 'all', label: t('every group matches') },
						{ value: 'any', label: t('any group matches') },
					]}
					onChange={(value) => props.onChange({ ...set, match: value as 'all' | 'any' })}
				/>
			) : null}

			{groups.map((group, groupIndex) => (
				<div key={groupIndex} className='rounded-md border border-gray-200 bg-white p-2'>
					<div className='mb-2 flex items-center justify-between gap-2'>
						<div className='flex items-center gap-2 text-xs'>
							<span>{t('Match')}</span>
							<LogicSelect
								name={`group-match-${groupIndex}`}
								label={t('Match conditions')}
								value={group.match}
								options={[
									{ value: 'all', label: t('all conditions') },
									{ value: 'any', label: t('any condition') },
								]}
								onChange={(value) => updateGroup(groupIndex, { ...group, match: value as 'all' | 'any' })}
							/>
						</div>
						<Button
							type='button'
							variant='simple'
							size='small'
							aria-label={t('Remove group')}
							onClick={() => props.onChange({ ...set, groups: groups.filter((_, i) => i !== groupIndex) })}
							LeftIcon={<TrashIcon className='h-4 w-4' />}
						/>
					</div>

					<div className='flex flex-col gap-2'>
						{group.conditions.map((condition, conditionIndex) => {
							const field = props.fields.find((item) => item.name === condition.field);
							return (
								<div key={conditionIndex} className='grid grid-cols-1 items-end gap-2 sm:grid-cols-[1.2fr_1fr_1fr_auto]'>
									<LogicSelect
										name={`field-${groupIndex}-${conditionIndex}`}
										label={t('Field')}
										value={condition.field}
										options={props.fields.map((item) => ({ value: item.name, label: item.label }))}
										onChange={(value) => updateCondition(groupIndex, conditionIndex, { ...condition, field: value })}
									/>
									<LogicSelect
										name={`operator-${groupIndex}-${conditionIndex}`}
										label={t('Operator')}
										value={condition.operator}
										options={logicOperators.map((operator) => ({ value: operator, label: operatorLabel(t, operator) }))}
										onChange={(value) => updateCondition(groupIndex, conditionIndex, { ...condition, operator: value as LogicOperator })}
									/>
									<ValueInput
										name={`value-${groupIndex}-${conditionIndex}`}
										condition={condition}
										field={field}
										onChange={(next) => updateCondition(groupIndex, conditionIndex, next)}
									/>
									<Button
										type='button'
										variant='simple'
										size='small'
										aria-label={t('Remove condition')}
										onClick={() => updateGroup(groupIndex, { ...group, conditions: group.conditions.filter((_, i) => i !== conditionIndex) })}
										LeftIcon={<TrashIcon className='h-4 w-4' />}
									/>
								</div>
							);
						})}
					</div>

					<Button
						type='button'
						className='mt-2'
						variant='simple'
						size='small'
						onClick={() => updateGroup(groupIndex, { ...group, conditions: [...group.conditions, { ...emptyCondition }] })}
						LeftIcon={<PlusIcon className='h-4 w-4' />}
					>
						{t('Add condition')}
					</Button>
				</div>
			))}

			<Button
				type='button'
				variant='simple'
				size='small'
				onClick={() => props.onChange({ ...set, groups: [...groups, { match: 'all', conditions: [{ ...emptyCondition }] }] })}
				LeftIcon={<PlusIcon className='h-4 w-4' />}
			>
				{t('Add condition group')}
			</Button>
		</div>
	);
}

function ConditionSection(props: {
	title: string;
	hint: string;
	value?: LogicConditionSet;
	onChange: (value: LogicConditionSet | undefined) => void;
	fields: LogicField[];
	addLabel: string;
	removeLabel: string;
}) {
	const { t } = useTranslation();
	if (!props.value) {
		return (
			<div className='flex items-center justify-between gap-2'>
				<span className='text-sm'>{props.title}</span>
				<Button
					type='button'
					variant='simple'
					size='small'
					aria-label={props.addLabel}
					onClick={() => props.onChange(emptyConditionSet())}
					LeftIcon={<PlusIcon className='h-4 w-4' />}
				>
					{t('Add')}
				</Button>
			</div>
		);
	}
	return (
		<div className='flex flex-col gap-2'>
			<div className='flex items-center justify-between gap-2'>
				<span className='text-sm font-medium'>{props.title}</span>
				<Button
					type='button'
					variant='simple'
					size='small'
					aria-label={props.removeLabel}
					onClick={() => props.onChange(undefined)}
					LeftIcon={<TrashIcon className='h-4 w-4' />}
				>
					{t('Remove')}
				</Button>
			</div>
			<p className='text-xs text-gray-500'>{props.hint}</p>
			<ConditionSetEditor value={props.value} onChange={props.onChange} fields={props.fields} />
		</div>
	);
}

// LogicEditor edits the structured logic prop: show/require for any element,
// plus ordered jump rules for a page break.
export function LogicEditor(props: {
	value: FormLogic;
	onChange: (logic: FormLogic) => void;
	fields: LogicField[];
	pageCount: number;
	isPageBreak: boolean;
}) {
	const { t } = useTranslation();
	const logic = props.value ?? {};
	const jumps = logic.jumps ?? [];

	function updateJump(index: number, jump: { condition: LogicConditionSet; target: number | 'end' }) {
		props.onChange({ ...logic, jumps: jumps.map((item, i) => (i === index ? jump : item)) });
	}

	return (
		<div className='flex flex-col gap-4'>
			<ConditionSection
				title={props.isPageBreak ? t('Show this page when') : t('Show this element when')}
				hint={t('The element is hidden unless every rule matches. Empty values mean the field has an answer.')}
				value={logic.show}
				onChange={(show) => props.onChange({ ...logic, show })}
				fields={props.fields}
				addLabel={t('Add show condition')}
				removeLabel={t('Remove show condition')}
			/>

			{props.isPageBreak ? (
				<div className='flex flex-col gap-2'>
					<span className='text-sm font-medium'>{t('Jump rules')}</span>
					<p className='text-xs text-gray-500'>{t('The first matching rule wins. A jump can move forward, backward or end the form.')}</p>
					{jumps.map((jump, index) => (
						<div key={index} className='flex flex-col gap-2 rounded-md border border-gray-200 bg-white p-2'>
							<div className='flex items-center justify-between gap-2'>
								<span className='text-xs font-medium'>{t('Rule {{index}}', { index: index + 1 })}</span>
								<Button
									type='button'
									variant='simple'
									size='small'
									aria-label={t('Remove rule')}
									onClick={() => props.onChange({ ...logic, jumps: jumps.filter((_, i) => i !== index) })}
									LeftIcon={<TrashIcon className='h-4 w-4' />}
								/>
							</div>
							<ConditionSetEditor value={jump.condition} onChange={(condition) => updateJump(index, { ...jump, condition })} fields={props.fields} />
							<LogicSelect
								name={`jump-target-${index}`}
								label={t('Go to')}
								value={String(jump.target)}
								options={[
									...Array.from({ length: props.pageCount }, (_, page) => ({
										value: String(page + 1),
										label: t('Page {{page}}', { page: page + 1 }),
									})),
									{ value: 'end', label: t('End the form') },
								]}
								onChange={(value) => updateJump(index, { ...jump, target: value === 'end' ? 'end' : Number(value) })}
							/>
						</div>
					))}
					<Button
						type='button'
						variant='simple'
						size='small'
						onClick={() => props.onChange({ ...logic, jumps: [...jumps, { condition: emptyConditionSet(), target: Math.min(props.pageCount, 2) }] })}
						LeftIcon={<PlusIcon className='h-4 w-4' />}
					>
						{t('Add jump rule')}
					</Button>
				</div>
			) : (
				<ConditionSection
					title={t('Require this element when')}
					hint={t('The element becomes required while it is shown and every rule matches.')}
					value={logic.require}
					onChange={(require) => props.onChange({ ...logic, require })}
					fields={props.fields}
					addLabel={t('Add require condition')}
					removeLabel={t('Remove require condition')}
				/>
			)}
		</div>
	);
}

export function LogicIssues(props: { issues: LogicIssue[] }) {
	const { t } = useTranslation();
	if (props.issues.length === 0) return null;
	return (
		<div className='flex flex-col gap-1'>
			{props.issues.map((issue, index) => (
				<p key={index} className={`text-xs ${issue.severity === 'error' ? 'text-danger' : 'text-warning'}`}>
					{issue.severity === 'error' ? t('Error') : t('Warning')}: {t(issue.message)}
				</p>
			))}
		</div>
	);
}

export function pruneLogic(logic: FormLogic): FormLogic {
	const pruned: FormLogic = {};
	if (logic.show && conditionCount(logic.show) > 0) pruned.show = logic.show;
	if (logic.require && conditionCount(logic.require) > 0) pruned.require = logic.require;
	const jumps = (logic.jumps ?? []).filter((jump) => conditionCount(jump.condition) > 0);
	if (jumps.length > 0) pruned.jumps = jumps;
	return pruned;
}
