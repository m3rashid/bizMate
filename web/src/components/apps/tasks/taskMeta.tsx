'use client';

import { Chip } from '@/components/lib/chip';
import { TaskStatus } from '@/utils/types';
import { useTranslation } from 'react-i18next';

export const taskStatusValues = ['todo', 'in_progress', 'done', 'canceled'] as const;

const statusVariants: Record<TaskStatus, 'simple' | 'primary' | 'success' | 'danger' | 'disabled' | 'secondary'> = {
	todo: 'simple',
	in_progress: 'primary',
	done: 'success',
	canceled: 'disabled',
};

const priorityVariants = ['simple', 'simple', 'secondary', 'primary', 'danger'] as const;

export function useTaskStatusOptions() {
	const { t } = useTranslation();
	return [
		{ value: 'todo', label: t('To do') },
		{ value: 'in_progress', label: t('In progress') },
		{ value: 'done', label: t('Done') },
		{ value: 'canceled', label: t('Canceled') },
	];
}

export function useTaskPriorityOptions() {
	const { t } = useTranslation();
	return [
		{ value: '0', label: t('No priority') },
		{ value: '1', label: t('Low') },
		{ value: '2', label: t('Medium') },
		{ value: '3', label: t('High') },
		{ value: '4', label: t('Urgent') },
	];
}

export function TaskStatusChip(props: { status: TaskStatus }) {
	const { t } = useTranslation();
	const labels: Record<TaskStatus, string> = {
		todo: t('To do'),
		in_progress: t('In progress'),
		done: t('Done'),
		canceled: t('Canceled'),
	};
	return (
		<Chip size='small' variant={statusVariants[props.status] || 'simple'}>
			{labels[props.status] || props.status}
		</Chip>
	);
}

export function TaskPriorityChip(props: { priority: number }) {
	const { t } = useTranslation();
	if (!props.priority) return null;
	const labels = [t('No priority'), t('Low'), t('Medium'), t('High'), t('Urgent')];
	return (
		<Chip size='small' variant={priorityVariants[props.priority] || 'simple'}>
			{labels[props.priority] || props.priority}
		</Chip>
	);
}
