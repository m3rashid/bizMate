'use client';

import { FormView } from './singleFormView';
import { isElementRequired, isElementVisible } from './logic';
import { apiClient } from '@/api/config';
import { uploadFormFile, useGetSingleFormById, useSubmitFormResponseMutation } from '@/api/forms/client';
import { PageLoader } from '@/components/lib/loaders';
import FaceFrownIcon from '@heroicons/react/24/outline/FaceFrownIcon';
import HandThumbUpIcon from '@heroicons/react/24/outline/HandThumbUpIcon';
import { FormEvent, MouseEvent, useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

type FormFillupProps = {
	formId: string;
	workspaceId: string;
	loggedIn: boolean;
};

export const FormFillup = (props: FormFillupProps) => {
	const { t } = useTranslation();
	const formRef = useRef<HTMLFormElement>(null);

	const { data: formRes, isLoading } = useGetSingleFormById(props.workspaceId, props.formId);
	const { mutate, isSuccess: formResponseSubmitted } = useSubmitFormResponseMutation(props.workspaceId, props.formId, formRef);

	const form = formRes?.data;
	const primaryColor = form?.primary_color && /^#[0-9a-fA-F]{3,8}$/.test(form.primary_color) ? form.primary_color : undefined;
	const redirectUrl = form?.redirect_url && /^https?:\/\//i.test(form.redirect_url) ? form.redirect_url : undefined;

	// a form can hand the responder to its own page after a successful submit
	useEffect(() => {
		if (formResponseSubmitted && redirectUrl) window.location.replace(redirectUrl);
	}, [formResponseSubmitted, redirectUrl]);

	// one view per page load, only once the form actually renders (the same
	// checks as below); a failure never blocks the form
	const canDisplayForm = !!formRes?.data && !!formRes.data.active && (props.loggedIn || !!formRes.data.allow_anonymous_responses);
	const recordedView = useRef(false);
	useEffect(() => {
		if (recordedView.current || !canDisplayForm) return;
		recordedView.current = true;
		apiClient(`/${props.workspaceId}/forms/${props.formId}/viewed`, { method: 'POST' }).catch(() => {});
	}, [canDisplayForm, props.workspaceId, props.formId]);

	function handleSubmit(e: FormEvent<HTMLFormElement>) {
		e.preventDefault();
		void submitResponse(e);
	}

	async function submitResponse(e: FormEvent<HTMLFormElement>) {
		try {
			const formData = Object.fromEntries(new FormData(e.target as HTMLFormElement).entries()) as any;
			const currentFormMeta = formRes?.data.form_body || [];

			// normalize widget values into the shapes the API validates: select
			// lists submit JSON, numbers/ratings submit strings, files must be
			// uploaded before the response can be sent
			for (let i = 0; i < currentFormMeta.length; i++) {
				const element = currentFormMeta[i];
				const name = element.props.name as string;
				if (!name) continue;
				const value = formData[name];

				if (element.name === 'togglerInput') {
					formData[name] = value === 'on';
				} else if (element.name === 'multiSelectInput' && typeof value === 'string') {
					try {
						formData[name] = JSON.parse(value);
					} catch {
						formData[name] = [];
					}
				} else if ((element.name === 'numberInput' || element.name === 'ratingInput') && value !== undefined && value !== '') {
					formData[name] = Number(value);
				} else if (element.name === 'fileUploadInput' && value instanceof File) {
					if (value.size === 0) delete formData[name];
					else formData[name] = await uploadFormFile(props.workspaceId, props.formId, value);
				}

				// the free-text "Other" choice replaces the placeholder option
				if (element.props.allowOther) {
					if (formData[name] === '__other__') {
						formData[name] = formData[`${name}__other`] ?? '';
					} else if (Array.isArray(formData[name]) && formData[name].includes('__other__')) {
						formData[name] = formData[name].map((item: string) => (item === '__other__' ? formData[`${name}__other`] ?? '' : item)).filter(Boolean);
					}
					delete formData[`${name}__other`];
				}
			}

			// an answer to a hidden question is stale: do not store or validate it
			for (let i = 0; i < currentFormMeta.length; i++) {
				const name = currentFormMeta[i].props.name as string;
				if (name && !isElementVisible(currentFormMeta[i], formData)) delete formData[name];
			}

			for (let i = 0; i < currentFormMeta.length; i++) {
				const name = currentFormMeta[i].props.name as string;
				if (!name || typeof formData[name] === 'boolean') continue;
				if (isElementRequired(currentFormMeta[i], formData) && !formData[name]) {
					toast.error(t('"{{label}}" is a required field, it must have a value', { label: currentFormMeta[i].props.label }));
					return;
				}
			}
			mutate({ response: formData });
		} catch (err: any) {
			toast.error(err.message || t('Unable to submit response, please try again'));
		}
	}

	function handleCancel(e: MouseEvent<HTMLButtonElement>) {
		e.preventDefault();
		formRef.current?.reset();
	}

	if (isLoading) return <PageLoader />;

	if (!formRes || !formRes.data.active || (!props.loggedIn && !formRes.data.allow_anonymous_responses)) {
		return (
			<div className='flex h-screen flex-col items-center justify-center gap-8 p-4'>
				<label className='text-3xl font-bold leading-6 text-gray-900'>
					{!formRes
						? t('Form not found')
						: !formRes.data.active
							? t('This Form is not accepting responses')
							: !props.loggedIn && !formRes.data.allow_anonymous_responses
								? t('You need to be logged in to fill this form')
								: ''}
				</label>
				<FaceFrownIcon className='h-24 w-24' />
			</div>
		);
	}

	return formResponseSubmitted ? (
		<div className='flex h-[calc(100vh-48px)] items-center justify-center'>
			{redirectUrl ? (
				<PageLoader />
			) : (
				<div className='flex items-center gap-4 rounded-lg bg-successLight p-4 px-16'>
					<HandThumbUpIcon className='h-8 w-8 animate-bounce' />
					<h1>{form?.thank_you_message || t('Your response was recorded')}</h1>
				</div>
			)}
		</div>
	) : (
		<div className='flex w-full flex-col items-center gap-4'>
			{form?.logo_url ? (
				// eslint-disable-next-line @next/next/no-img-element
				<img src={form.logo_url} alt={form.title} className='max-h-16 max-w-[650px] object-contain' />
			) : null}
			<FormView
				formRef={formRef}
				type='fill'
				form={form!}
				primaryColor={primaryColor}
				onSubmitClick={handleSubmit}
				onCancelClick={handleCancel}
			/>
		</div>
	);
};
