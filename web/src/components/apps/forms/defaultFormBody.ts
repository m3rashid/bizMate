import { FormElementType } from './renderer/types';

export function getDefaultFormBody(t: (key: string) => string): FormElementType[] {
	return [
		{
			id: '$name$',
			name: 'input',
			props: { name: 'name', label: t('Name'), descriptionText: t('Please enter your full name here') },
		},
	];
}
