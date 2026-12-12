import FormRenderer from '@/components/apps/forms/renderer';
import { FormElementType, Props } from '@/components/apps/forms/renderer/types';
import { flattenFormBody } from '@/components/apps/forms/designer/logic';
import { Button } from '@/components/lib/button';
import { useFormDesigner } from '@/hooks/formDesigner';
import { camelCaseToSentenceCase } from '@/utils/helpers';
import { useMemo, useRef } from 'react';
import { useTranslation } from 'react-i18next';

type PropsToFormBodyProps = { _props: Props; values: Record<string, any>; t: (key: string) => string };
function propsToFormBody({ _props, values, t }: PropsToFormBodyProps): FormElementType[] {
	const formBody: FormElementType[] = [];

	const props = Object.entries(_props);
	for (let i = 0; i < props.length; i++) {
		const [key, [required, description, value]] = props[i];
		// the field id is also its React key: it must stay stable while the form
		// re-renders live on every keystroke, or the inputs remount and lose focus
		const id = key;
		if (value === 'string') {
			formBody.push({
				id,
				name: 'input',
				props: { required, name: key, defaultValue: values[key], descriptionText: t(description), label: t(camelCaseToSentenceCase(key)) },
			});
		} else if (value === 'textarea') {
			formBody.push({
				id,
				name: 'textareaInput',
				props: { required, name: key, defaultValue: values[key], descriptionText: t(description), label: t(camelCaseToSentenceCase(key)) },
			});
		} else if (value === 'number') {
			formBody.push({
				id,
				name: 'input',
				props: {
					required,
					name: key,
					type: 'number',
					defaultValue: values[key],
					descriptionText: t(description),
					label: t(camelCaseToSentenceCase(key)),
				},
			});
		} else if (value === 'boolean') {
			formBody.push({
				id,
				name: 'togglerInput',
				props: {
					required,
					name: key,
					descriptionText: t(description),
					label: t(camelCaseToSentenceCase(key)),
					defaultValue: values[key] ? values[key] : 'off',
					defaultChecked: values[key] ? values[key] === 'on' : false,
				},
			});
		} else if (Array.isArray(value)) {
			formBody.push({
				id,
				name: 'singleSelectInput',
				props: {
					required,
					name: key,
					descriptionText: t(description),
					label: t(camelCaseToSentenceCase(key)),
					default: values[key],
					options: value.map((t) => (typeof t === 'string' ? { name: key, value: t, label: camelCaseToSentenceCase(t) } : t)),
				},
			});
		} else if (value === 'selectOptions') {
			formBody.push({ id, name: 'selectListInput', props: { name: 'options', required: true, initialOptions: values.options } });
		} else if (value === 'children') {
		}
	}
	return formBody;
}

export function RightSidebar() {
	const { t } = useTranslation();
	const { selectedNode, getSelectedNodeProps, updateNode, setFormDesigner, duplicateNode, formBody: designerFormBody } = useFormDesigner();

	const formRef = useRef<HTMLFormElement>(null);

	// eslint-disable-next-line react-hooks/exhaustive-deps
	const { formBody, logicBody } = useMemo(() => {
		const baseBody = propsToFormBody({ ...getSelectedNodeProps(), t });
		const conditions: FormElementType[] = [];
		if (!selectedNode) return { formBody: baseBody, logicBody: conditions };

		const id = (key: string) => `logic-${key}`;
		const fieldOptions = [
			{ label: t('Always'), value: '' },
			...flattenFormBody(designerFormBody)
				.filter((element) => element.props?.name && element.id !== selectedNode.id)
				.map((element) => ({ label: String(element.props.label || element.props.name), value: String(element.props.name) })),
		];

		if (selectedNode.name === 'pageBreak') {
			conditions.push(
				{
					id: id('jumpIfField'),
					name: 'singleSelectInput',
					props: { name: 'jumpIfField', label: t('Jump to page when field'), options: fieldOptions, default: selectedNode.props.jumpIfField },
				},
				{
					id: id('jumpIfValue'),
					name: 'input',
					props: { name: 'jumpIfValue', label: t('Jump to page when value'), defaultValue: selectedNode.props.jumpIfValue },
				},
				{
					id: id('jumpToPage'),
					name: 'input',
					props: { name: 'jumpToPage', label: t('Jump to page number'), type: 'number', min: 1, defaultValue: selectedNode.props.jumpToPage },
				}
			);
			return { formBody: baseBody, logicBody: conditions };
		}

		conditions.push(
			{
				id: id('showIfField'),
				name: 'singleSelectInput',
				props: { name: 'showIfField', label: t('Show only when field'), options: fieldOptions, default: selectedNode.props.showIfField },
			},
			{
				id: id('showIfValue'),
				name: 'input',
				props: { name: 'showIfValue', label: t('Show only when value'), defaultValue: selectedNode.props.showIfValue },
			},
			{
				id: id('requiredIfField'),
				name: 'singleSelectInput',
				props: { name: 'requiredIfField', label: t('Required when field'), options: fieldOptions, default: selectedNode.props.requiredIfField },
			},
			{
				id: id('requiredIfValue'),
				name: 'input',
				props: { name: 'requiredIfValue', label: t('Required when value'), defaultValue: selectedNode.props.requiredIfValue },
			}
		);

		if (['singleSelectInput', 'radioInput', 'multiSelectInput'].includes(selectedNode.name)) {
			conditions.push({
				id: id('allowOther'),
				name: 'togglerInput',
				props: { name: 'allowOther', label: t('Allow "Other" option with free text'), defaultChecked: !!selectedNode.props.allowOther },
			});
		}
		return { formBody: baseBody, logicBody: conditions };
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [selectedNode, t, designerFormBody]);

	function applyChanges() {
		const form = formRef.current;
		if (!form) return;

		const formData = Object.fromEntries(new FormData(form).entries()) as any;
		// native checkboxes submit 'on' and native numbers submit strings: convert
		// every designer prop back to the type the form body stores
		const { _props } = getSelectedNodeProps();
		for (const [key, [, , valueType]] of Object.entries(_props || {})) {
			if (valueType === 'boolean') formData[key] = formData[key] === 'on';
			if (valueType === 'number') {
				// an untouched number field must not be saved as an empty string
				if (formData[key] === '' || formData[key] === undefined) delete formData[key];
				else formData[key] = Number(formData[key]);
			}
		}
		if (selectedNode) {
			let options: string[] = [];
			if (selectedNode.name === 'singleSelectInput' || selectedNode.name === 'radioInput' || selectedNode.name === 'multiSelectInput') {
				try {
					options = JSON.parse(formData.options);
				} catch {
					options = [];
				}
				formData.options = options;
			}

			// logic props are rendered outside the widget prop schema
			for (const key of ['showIfField', 'showIfValue', 'requiredIfField', 'requiredIfValue', 'jumpIfField', 'jumpIfValue', 'jumpToPage']) {
				if (formData[key] === '' || formData[key] === undefined) delete formData[key];
			}
			if (formData.jumpToPage !== undefined) formData.jumpToPage = Number(formData.jumpToPage);
			if (formData.allowOther !== undefined) formData.allowOther = formData.allowOther === 'on';

			updateNode(selectedNode.id, formData);
		} else {
			setFormDesigner((prev) => ({
				...prev,
				rootProps: {
					cancelText: formData.cancelText || prev.rootProps.cancelText,
					submitText: formData.submitText || prev.rootProps.submitText,
				},
			}));
		}
	}

	return (
		<div className='w-full shrink-0 bg-gray-100 shadow-sm lg:min-w-72 lg:max-w-80'>
			<form ref={formRef} className='flex h-full flex-col' onChange={applyChanges} onSubmit={(e) => e.preventDefault()}>
				<div className='flex items-center justify-between gap-2 border-b border-b-gray-200 px-3 py-2'>
					<h2 className='text-base font-semibold'>{selectedNode ? t('Element settings') : t('Form Settings')}</h2>
					{selectedNode ? (
						<Button size='small' type='button' variant='simple' className='py-1' onClick={() => duplicateNode(selectedNode.id)}>
							{t('Duplicate')}
						</Button>
					) : null}
				</div>

				<div className='flex min-h-0 flex-grow flex-col gap-3 overflow-y-auto p-3'>
					<FormRenderer formBody={formBody} className='flex flex-col gap-3' />
					{logicBody.length > 0 ? (
						<details className='rounded-md border border-gray-200 bg-white px-3 py-2'>
							<summary className='cursor-pointer select-none text-sm font-medium text-gray-700'>{t('Logic')}</summary>
							<FormRenderer formBody={logicBody} className='mt-3 flex flex-col gap-3' />
						</details>
					) : null}
				</div>
			</form>
		</div>
	);
}
