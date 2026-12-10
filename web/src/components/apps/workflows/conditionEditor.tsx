'use client';

import { operatorOptions, operatorsWithoutValue } from './meta';
import { Button } from '@/components/lib/button';
import { Input } from '@/components/lib/input';
import { SingleSelectInput } from '@/components/lib/singleSelectInput';
import { WorkflowCondition, WorkflowConditionGroup, WorkflowConditionSet } from '@/utils/types';
import PlusIcon from '@heroicons/react/24/outline/PlusIcon';
import TrashIcon from '@heroicons/react/24/outline/TrashIcon';
import { useId } from 'react';
import { useTranslation } from 'react-i18next';

const emptyCondition: WorkflowCondition = { field: '', operator: 'equals', value: '' };

export function ConditionSetEditor(props: {
	value?: WorkflowConditionSet;
	onChange: (value: WorkflowConditionSet) => void;
	fieldSuggestions?: string[];
	compact?: boolean;
	errors?: Record<string, string>;
	pathPrefix?: string;
}) {
	const { t } = useTranslation();
	const listId = useId();
	const pathPrefix = props.pathPrefix ?? 'conditions';
	const set: WorkflowConditionSet = props.value ?? { match: 'all', groups: [] };
	const groups = set.groups ?? [];

	function updateGroup(index: number, group: WorkflowConditionGroup) {
		props.onChange({ ...set, groups: set.groups.map((item, i) => (i === index ? group : item)) });
	}

	function addGroup() {
		props.onChange({ ...set, groups: [...groups, { match: 'all', conditions: [emptyCondition] }] });
	}

	function removeGroup(index: number) {
		props.onChange({ ...set, groups: groups.filter((_, i) => i !== index) });
	}

	function updateCondition(groupIndex: number, conditionIndex: number, condition: WorkflowCondition) {
		const group = groups[groupIndex];
		updateGroup(groupIndex, {
			...group,
			conditions: group.conditions.map((item, i) => (i === conditionIndex ? condition : item)),
		});
	}

	function addCondition(groupIndex: number) {
		const group = groups[groupIndex];
		updateGroup(groupIndex, { ...group, conditions: [...group.conditions, emptyCondition] });
	}

	function removeCondition(groupIndex: number, conditionIndex: number) {
		const group = groups[groupIndex];
		updateGroup(groupIndex, { ...group, conditions: group.conditions.filter((_, i) => i !== conditionIndex) });
	}

	return (
		<div className='flex flex-col gap-3'>
			<datalist id={listId}>
				{(props.fieldSuggestions || []).map((field) => (
					<option key={field} value={field} />
				))}
			</datalist>

			{groups.length > 1 ? (
				<SingleSelectInput
					name='match'
					label={t('Run when')}
					value={set.match}
					options={[
						{ value: 'all', label: t('every condition group matches') },
						{ value: 'any', label: t('any condition group matches') },
					]}
					onChange={(value) => props.onChange({ ...set, match: value as 'all' | 'any' })}
				/>
			) : null}

			{groups.map((group, groupIndex) => (
				<div key={groupIndex} className='border-cardBorder rounded-md border p-3'>
					<div className='mb-2 flex items-center justify-between gap-2'>
						<div className='flex items-center gap-2 text-sm'>
							<span>{t('Match')}</span>
							<SingleSelectInput
								name={`group-match-${groupIndex}`}
								value={group.match}
								options={[
									{ value: 'all', label: t('all conditions') },
									{ value: 'any', label: t('any condition') },
								]}
								onChange={(value) => updateGroup(groupIndex, { ...group, match: value as 'all' | 'any' })}
							/>
						</div>
						<Button type='button' variant='simple' size='small' onClick={() => removeGroup(groupIndex)} LeftIcon={<TrashIcon className='h-4 w-4' />}>
							{t('Remove group')}
						</Button>
					</div>

					<div className='flex flex-col gap-2'>
						{group.conditions.map((condition, conditionIndex) => (
							<div key={conditionIndex} className='grid grid-cols-1 items-end gap-2 sm:grid-cols-[1.4fr_1fr_1fr_auto]'>
								<Input
									name={`field-${groupIndex}-${conditionIndex}`}
									label={t('Field')}
									list={listId}
									placeholder='response.email'
									value={condition.field}
									onChange={(e) => updateCondition(groupIndex, conditionIndex, { ...condition, field: e.target.value })}
								/>
								<SingleSelectInput
									name={`operator-${groupIndex}-${conditionIndex}`}
									label={t('Operator')}
									value={condition.operator}
									options={operatorOptions(t)}
									onChange={(value) => updateCondition(groupIndex, conditionIndex, { ...condition, operator: value })}
								/>
								{operatorsWithoutValue.includes(condition.operator) ? (
									<div className='pb-2 text-sm text-disabled'>{t('No value needed')}</div>
								) : (
									<Input
										name={`value-${groupIndex}-${conditionIndex}`}
										label={t('Value')}
										value={typeof condition.value === 'string' ? condition.value : JSON.stringify(condition.value ?? '')}
										onChange={(e) => updateCondition(groupIndex, conditionIndex, { ...condition, value: e.target.value })}
									/>
								)}
								<Button
									type='button'
									variant='simple'
									size='small'
									aria-label={t('Remove condition')}
									onClick={() => removeCondition(groupIndex, conditionIndex)}
									LeftIcon={<TrashIcon className='h-4 w-4' />}
								>
									{t('Remove')}
								</Button>
								{props.errors?.[`${pathPrefix}.${groupIndex}.${conditionIndex}`] ? (
									<p className='text-xs text-danger sm:col-span-4'>{t(props.errors[`${pathPrefix}.${groupIndex}.${conditionIndex}`])}</p>
								) : null}
							</div>
						))}
					</div>

					<Button
						type='button'
						className='mt-2'
						variant='simple'
						size='small'
						onClick={() => addCondition(groupIndex)}
						LeftIcon={<PlusIcon className='h-4 w-4' />}
					>
						{t('Add condition')}
					</Button>
				</div>
			))}

			<Button type='button' variant='simple' size='small' onClick={addGroup} LeftIcon={<PlusIcon className='h-4 w-4' />}>
				{t('Add condition group')}
			</Button>
		</div>
	);
}
