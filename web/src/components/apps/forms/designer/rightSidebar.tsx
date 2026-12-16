import FormRenderer from '@/components/apps/forms/renderer';
import { FormElementType, Props } from '@/components/apps/forms/renderer/types';
import { elementLogic, lintLogic } from '@/components/apps/forms/designer/logic';
import { LogicEditor, logicFields, LogicIssues, pruneLogic } from '@/components/apps/forms/designer/logicEditor';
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
	const formBody = useMemo(() => {
		const baseBody = propsToFormBody({ ...getSelectedNodeProps(), t });
		if (!selectedNode) return baseBody;

		if (selectedNode.name !== 'pageBreak' && ['singleSelectInput', 'radioInput', 'multiSelectInput'].includes(selectedNode.name)) {
			const id = 'logic-allowOther';
			baseBody.push({
				id,
				name: 'togglerInput',
				props: { name: 'allowOther', label: t('Allow "Other" option with free text'), defaultChecked: !!selectedNode.props.allowOther },
			});
		}
		return baseBody;
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [selectedNode, t, designerFormBody]);

	const logicIssues = useMemo(() => lintLogic(designerFormBody), [designerFormBody]);
	const pageCount = useMemo(() => designerFormBody.filter((element) => element.name === 'pageBreak').length + 1, [designerFormBody]);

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

			// logic is edited by its own editor, not through FormData: keep it
			// on the node when the rest of the props are re-saved
			if (selectedNode.props.logic !== undefined) formData.logic = selectedNode.props.logic;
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
		<div className='w-full shrink-0 bg-gray-100 shadow-xs lg:max-w-80 lg:min-w-72'>
			<form ref={formRef} className='flex h-full flex-col' onChange={applyChanges} onSubmit={(e) => e.preventDefault()}>
				<div className='flex items-center justify-between gap-2 border-b border-b-gray-200 px-3 py-2'>
					<h2 className='text-base font-semibold'>{selectedNode ? t('Element settings') : t('Form Settings')}</h2>
					{selectedNode ? (
						<Button size='small' type='button' variant='simple' className='py-1' onClick={() => duplicateNode(selectedNode.id)}>
							{t('Duplicate')}
						</Button>
					) : null}
				</div>

				<div className='flex min-h-0 grow flex-col gap-3 overflow-y-auto p-3'>
					{/* remount on selection: the widgets are uncontrolled (defaultValue),
					    so reusing the DOM inputs would show and save the previous element's props */}
					<FormRenderer key={selectedNode?.id ?? 'root'} formBody={formBody} className='flex flex-col gap-3' />
					{selectedNode ? (
						<details className='rounded-md border border-gray-200 bg-white px-3 py-2' open>
							<summary className='cursor-pointer text-sm font-medium text-gray-700 select-none'>{t('Logic')}</summary>
							{/* logic edits keep their own state: without this the form-wide
							    onChange would re-save the props captured before the edit */}
							<div className='mt-3 flex flex-col gap-4' onChange={(event) => event.stopPropagation()}>
								<LogicEditor
									value={elementLogic(selectedNode)}
									onChange={(logic) => {
										const pruned = pruneLogic(logic);
										const nextProps = { ...selectedNode.props };
										if (Object.keys(pruned).length > 0) nextProps.logic = pruned;
										else delete nextProps.logic;
										updateNode(selectedNode.id, nextProps);
									}}
									fields={logicFields(designerFormBody, selectedNode.id)}
									pageCount={pageCount}
									isPageBreak={selectedNode.name === 'pageBreak'}
								/>
							</div>
						</details>
					) : null}
					{logicIssues.length > 0 ? (
						<details className='rounded-md border border-gray-200 bg-white px-3 py-2'>
							<summary className='cursor-pointer text-sm font-medium text-gray-700 select-none'>{t('Logic health')}</summary>
							<div className='mt-3'>
								<LogicIssues issues={logicIssues} />
							</div>
						</details>
					) : null}
				</div>
			</form>
		</div>
	);
}
