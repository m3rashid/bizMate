import { useCreateFormMutation, useUpdateFormMutation } from '@/api/forms/client';
import { getDefaultFormBody } from '@/components/apps/forms/defaultFormBody';
import { FormElementType as FormElementInstance, SupportedWidgetName } from '@/components/apps/forms/renderer/types';
import { Button } from '@/components/lib/button';
import { Modal } from '@/components/lib/modal';
import { ModalFooter } from '@/components/lib/modalFooter';
import { snakeCaseToSentenceCase } from '@/utils/helpers';
import { Form, StringBoolean } from '@/utils/types';
import dynamic from 'next/dynamic';
import { useRouter } from 'next/navigation';
import { FormEvent, useMemo } from 'react';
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
	const router = useRouter();

	const { mutate: createForm } = useCreateFormMutation(props.workspaceId, {
		onSuccess: (data) => {
			props.onClose();
			router.push(`/app/${props.workspaceId}/forms/${data.data}/designer`);
		},
	});

	const { mutate: updateForm } = useUpdateFormMutation(props.workspaceId, { onSuccess: props.onClose });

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
			[
				'closes_at',
				props.form?.closes_at ? toLocalDateTime(props.form.closes_at) : '',
				t('Closes at'),
				'input',
				false,
				{ type: 'datetime-local' },
			],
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
				true,
				{ defaultChecked: props.form?.allow_anonymous_responses },
			],
			[
				'allow_multiple_responses',
				props.form?.allow_multiple_responses ? 'on' : 'off',
				t('Can the user submit multiple responses?'),
				'togglerInput',
				true,
				{ defaultChecked: props.form?.allow_multiple_responses },
			],
		];

		if (props.form) {
			_formBody.push([
				'active',
				props.form.active ? 'on' : 'off',
				t('Is this form active'),
				'togglerInput',
				true,
				{ defaultChecked: props.form.active },
			]);
		}

		return editFormBody(_formBody, t);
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
			...(props.form ? { ...props.form, id: props.form.id } : { form_body: getDefaultFormBody(t) }),
			...formData,
			max_responses: Number(formData.max_responses || 0),
			closes_at: formData.closes_at ? new Date(formData.closes_at).toISOString() : null,
			one_response_per_email: handleStringBoolean(formData.one_response_per_email),
			allow_response_update: handleStringBoolean(formData.allow_response_update),
			allow_anonymous_responses: handleStringBoolean(formData.allow_anonymous_responses),
			allow_multiple_responses: handleStringBoolean(formData.allow_multiple_responses),
			active: handleStringBoolean(formData.active),
		};
		if (!props.form) createForm(form);
		else updateForm(form);
	}

	return (
		<Modal
			open={props.open}
			setOpen={props.onClose}
			title={props.form ? t('Edit Form ({{title}})', { title: props.form.title }) : t('Create new form')}
		>
			<form className='h-full' onSubmit={handleAddEditForm}>
				<FormRenderer formBody={formBody} className='flex h-full max-h-96 flex-grow flex-col gap-4 overflow-y-auto p-4' />

				<ModalFooter className='flex-grow-0 border-t border-borderColor px-3 py-2' left={<Button variant='simple' type='reset'>{t('Reset')}</Button>}>
					<Button type='submit'>{t('Save')}</Button>
				</ModalFooter>
			</form>
		</Modal>
	);
}

export default AddEditForm;
