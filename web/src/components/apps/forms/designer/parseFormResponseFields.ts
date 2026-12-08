import type { FormElementType } from '@/components/apps/forms/renderer/types';

export type FormResponseFields = Record<string, [string, boolean, boolean]>;

export function parseFormFields(elements: FormElementType[]): FormResponseFields {
	const fields: FormResponseFields = {};
	for (const element of elements) {
		if (element.props?.name) {
			fields[element.props.name] = [
				element.props.label || element.props.name,
				element.props.required || false,
				(element as { name: string }).name === 'richTextInput',
			];
		}
		Object.assign(fields, parseFormFields(element.children || []));
	}
	return fields;
}
