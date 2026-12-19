import { useNavigate } from '@tanstack/react-router';
import { useCreateFormMutation, useGetSingleFormById, useUpdateFormMutation } from '@/api/forms/client';
import { useGetWorkspaceMembersQuery, workspaceMemberOptions } from '@/api/workspaces/client';
import { getDefaultFormBody } from '@/components/apps/forms/defaultFormBody';
import { toLogicConditionSet, toWorkflowConditionSet } from '@/components/apps/forms/designer/logic';
import { ConditionSetEditor, emptyConditionSet, LogicSelect, logicFields } from '@/components/apps/forms/designer/logicEditor';
import { FormElementType as FormElementInstance, SupportedWidgetName } from '@/components/apps/forms/renderer/types';
import { Button } from '@/components/lib/button';
import { Modal } from '@/components/lib/modal';
import { ModalFooter } from '@/components/lib/modalFooter';
import { snakeCaseToSentenceCase } from '@/utils/helpers';
import { Form, FormNotificationRule, StringBoolean } from '@/utils/types';
import TrashIcon from '@heroicons/react/24/outline/TrashIcon';
import dynamic from '@/compat/dynamic';
import { FormEvent, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

const FormRenderer = dynamic(() => import('@/components/apps/forms/renderer'), { ssr: false, loading: () => <div className='h-96' /> });

export type AddEditFormProps = {
	open: boolean;
	onClose: () => void;
	workspaceId: string;
	form?: Form;
};

type EditFormBody = Array<[keyof Form, string | boolean | number, string, SupportedWidgetName, boolean?, Record<string, any>?]>;

// datetime-local shows local time; the stored instant is UTC
function toLocalDateTime(iso: string): string {
	const date = new Date(iso);
	return new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16);
}
function editFormBody(form: EditFormBody, t: (key: string) => string) {
	const formBody: FormElementInstance[] = [];
	for (let i = 0; i < form.length; i++) {
		formBody.push({
			id: form[i][0],
			name: form[i][3],
			props: {
				name: form[i][0],
				required: form[i][4],
				defaultValue: form[i][1],
				descriptionText: form[i][2],
				label: t(snakeCaseToSentenceCase(form[i][0])),
				...(form[i][5] || {}),
			},
		});
	}

	return formBody;
}

function AddEditForm(props: AddEditFormProps) {
	const { t } = useTranslation();
	const navigate = useNavigate();

	const { mutate: createForm } = useCreateFormMutation(props.workspaceId, {
		onSuccess: (data) => {
			props.onClose();
			navigate({ href: `/app/${props.workspaceId}/forms/${data.data}/designer` });
		},
	});

	const { mutate: updateForm } = useUpdateFormMutation(props.workspaceId, { onSuccess: props.onClose });

	// the list row omits the body and the routing rules: load the full form
	const { data: fullFormRes } = useGetSingleFormById(props.workspaceId, props.form?.id ?? '', !!props.form);
	const fullForm = fullFormRes?.data ?? props.form;

	// rules are local edits keyed to the form: a refetch must not overwrite them
	const [rulesState, setRulesState] = useState<{ formId?: string; rules: FormNotificationRule[] }>({ rules: [] });
	if (fullForm && rulesState.formId !== fullForm.id) {
		setRulesState({ formId: fullForm.id, rules: fullForm.notification_rules ?? [] });
	}
	const notificationRules = rulesState.rules;
	const setNotificationRules = (updater: (previous: FormNotificationRule[]) => FormNotificationRule[]) =>
		setRulesState((previous) => ({ ...previous, rules: updater(previous.rules) }));

	const { data: workspaceMembers } = useGetWorkspaceMembersQuery(props.workspaceId);
	const memberOptions = workspaceMemberOptions(workspaceMembers?.data ?? []);
	const conditionFields = fullForm?.form_body ? logicFields(fullForm.form_body) : [];

	const formBody = useMemo(() => {
		const _formBody: EditFormBody = [
			['title', props.form?.title || '', t('Form title'), 'input', true],
			['description', props.form?.description || '', t('Form description'), 'textareaInput'],
			['submit_text', props.form?.submit_text || t('Submit'), t('Text on the submit button'), 'input', false],
			['cancel_text', props.form?.cancel_text || t('Cancel'), t('Text on the cancel button'), 'input', false],
			['logo_url', props.form?.logo_url || '', t('Logo URL'), 'input'],
			['primary_color', props.form?.primary_color || '', t('Primary color (hex, e.g. #4f46e5)'), 'input'],
			['thank_you_message', props.form?.thank_you_message || '', t('Thank-you message'), 'textareaInput'],
			['redirect_url', props.form?.redirect_url || '', t('Redirect after submit URL'), 'input'],
			['max_responses', props.form?.max_responses || '', t('Maximum responses (0 = unlimited)'), 'input', false, { type: 'number', min: 0 }],
			['closes_at', props.form?.closes_at ? toLocalDateTime(props.form.closes_at) : '', t('Closes at'), 'input', false, { type: 'datetime-local' }],
			[
				'one_response_per_email',
				props.form?.one_response_per_email ? 'on' : 'off',
				t('One response per email'),
				'togglerInput',
				false,
				{ defaultChecked: props.form?.one_response_per_email },
			],
			[
				'allow_response_update',
				props.form?.allow_response_update ? 'on' : 'off',
				t('Allow responders to update their response'),
				'togglerInput',
				false,
				{ defaultChecked: props.form?.allow_response_update },
			],
			[
				'allow_anonymous_responses',
				props.form?.allow_anonymous_responses ? 'on' : 'off',
				t('Does the user need to be logged in to fill this form?'),
				'togglerInput',
				false,
				{ defaultChecked: props.form?.allow_anonymous_responses },
			],
			[
				'allow_multiple_responses',
				props.form?.allow_multiple_responses ? 'on' : 'off',
				t('Can the user submit multiple responses?'),
				'togglerInput',
				false,
				{ defaultChecked: props.form?.allow_multiple_responses },
			],
		];

		if (props.form) {
			_formBody.push([
				'active',
				props.form.active ? 'on' : 'off',
				t('Is this form active'),
				'togglerInput',
				false,
				{ defaultChecked: props.form.active },
			]);
		}

		// creating a form only needs a title and description; everything else lives in the designer's settings
		return editFormBody(props.form ? _formBody : _formBody.slice(0, 2), t);
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [props.form?.id, t]);

	function handleStringBoolean(entry?: StringBoolean) {
		return entry && entry === 'on' ? true : false;
	}

	function handleAddEditForm(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		const formData = Object.fromEntries(new FormData(e.target as HTMLFormElement).entries()) as any;
		formData.title = String(formData.title ?? '').trim();
		if (!formData.title) {
			toast.error(t('Form title is required'));
			return;
		}
		const form: Partial<Form> = {
			...(props.form
				? { ...props.form, id: props.form.id }
				: { form_body: getDefaultFormBody(t), submit_text: t('Submit'), cancel_text: t('Cancel') }),
			...formData,
			max_responses: Number(formData.max_responses || 0),
			closes_at: formData.closes_at ? new Date(formData.closes_at).toISOString() : null,
			one_response_per_email: handleStringBoolean(formData.one_response_per_email),
			allow_response_update: handleStringBoolean(formData.allow_response_update),
			allow_anonymous_responses: handleStringBoolean(formData.allow_anonymous_responses),
			allow_multiple_responses: handleStringBoolean(formData.allow_multiple_responses),
			active: props.form ? handleStringBoolean(formData.active) : true,
			...(props.form && rulesState.formId === props.form.id ? { notification_rules: notificationRules } : {}),
		};
		if (!props.form) createForm(form);
		else updateForm(form);
	}

	return (
		<Modal open={props.open} setOpen={props.onClose} title={props.form ? t('Edit Form ({{title}})', { title: props.form.title }) : t('New form')}>
			<form className='h-full' onSubmit={handleAddEditForm}>
				<div className='flex max-h-96 flex-col overflow-y-auto'>
					<FormRenderer formBody={formBody} className='flex grow flex-col gap-4 p-4' />
					{props.form ? (
						<div className='border-borderColor flex flex-col gap-3 border-t px-4 py-3'>
							<div className='flex items-start justify-between gap-2'>
								<div>
									<p className='text-sm font-semibold'>{t('Route response notifications')}</p>
									<p className='text-xs text-gray-500'>{t('The owner is always notified. Each matching rule also notifies its member.')}</p>
								</div>
								<Button
									type='button'
									size='small'
									variant='simple'
									onClick={() =>
										setNotificationRules((previous) => [...previous, { condition: toWorkflowConditionSet(emptyConditionSet()), user_ids: [] }])
									}
								>
									{t('Add rule')}
								</Button>
							</div>
							{notificationRules.map((rule, index) => (
								<div key={index} className='border-borderColor flex flex-col gap-2 rounded-md border p-2'>
									<div className='flex items-center justify-between'>
										<span className='text-xs font-medium'>{t('Rule {{index}}', { index: index + 1 })}</span>
										<Button
											type='button'
											size='small'
											variant='simple'
											aria-label={t('Remove rule')}
											onClick={() => setNotificationRules((previous) => previous.filter((_, i) => i !== index))}
											LeftIcon={<TrashIcon className='h-4 w-4' />}
										/>
									</div>
									<ConditionSetEditor
										value={toLogicConditionSet(rule.condition)}
										onChange={(condition) =>
											setNotificationRules((previous) =>
												previous.map((item, i) => (i === index ? { ...item, condition: toWorkflowConditionSet(condition) } : item))
											)
										}
										fields={conditionFields}
									/>
									<LogicSelect
										name={`notify-${index}`}
										label={t('Notify member')}
										value={rule.user_ids[0] ?? ''}
										options={[{ value: '', label: t('Nobody') }, ...memberOptions]}
										onChange={(value) =>
											setNotificationRules((previous) =>
												previous.map((item, i) => (i === index ? { ...item, user_ids: value ? [value] : [] } : item))
											)
										}
									/>
								</div>
							))}
						</div>
					) : null}
				</div>

				<ModalFooter
					className='border-borderColor grow-0 border-t px-3 py-2'
					left={
						<Button variant='simple' type='reset'>
							{t('Reset')}
						</Button>
					}
				>
					<Button type='submit'>{t('Save')}</Button>
				</ModalFooter>
			</form>
		</Modal>
	);
}

export default AddEditForm;
