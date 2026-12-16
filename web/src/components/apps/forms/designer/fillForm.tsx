'use client';

import { FormView } from './singleFormView';
import { FormAnswers, isElementRequired, isElementVisible } from './logic';
import { apiClient } from '@/api/config';
import {
	deleteFormDraft,
	saveFormDraft,
	uploadFormFile,
	useGetFormDraftQuery,
	useGetMyFormResponseQuery,
	useGetSingleFormById,
	useSubmitFormResponseMutation,
} from '@/api/forms/client';
import { PageLoader } from '@/components/lib/loaders';
import { BrandLogo } from '@/components/lib/brandLogo';
import HandThumbUpIcon from '@heroicons/react/24/outline/HandThumbUpIcon';
import Link from 'next/link';
import { FormEvent, MouseEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

type FormFillupProps = {
	formId: string;
	workspaceId: string;
	loggedIn: boolean;
};

// a stable per-form key lets an anonymous responder resume on this browser
function getDraftToken(formId: string): string {
	const key = `bizmate-form-draft-${formId}`;
	let token = window.localStorage.getItem(key);
	if (!token) {
		token = crypto.randomUUID();
		window.localStorage.setItem(key, token);
	}
	return token;
}

export const FormFillup = (props: FormFillupProps) => {
	const { t } = useTranslation();
	const formRef = useRef<HTMLFormElement>(null);
	const [draftToken, setDraftToken] = useState('');
	const [draftSaved, setDraftSaved] = useState(false);
	const saveTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
	const submittedRef = useRef(false);

	const { data: formRes, isLoading } = useGetSingleFormById(props.workspaceId, props.formId);
	const { mutate, isSuccess: formResponseSubmitted } = useSubmitFormResponseMutation(props.workspaceId, props.formId, formRef);

	useEffect(() => {
		setDraftToken(getDraftToken(props.formId));
	}, [props.formId]);

	const { data: draftRes, isPending: draftPending } = useGetFormDraftQuery(props.workspaceId, props.formId, draftToken);
	const { data: mineRes, isPending: minePending } = useGetMyFormResponseQuery(props.workspaceId, props.formId);

	const form = formRes?.data;
	const primaryColor = form?.primary_color && /^#[0-9a-fA-F]{3,8}$/.test(form.primary_color) ? form.primary_color : undefined;
	const redirectUrl = form?.redirect_url && /^https?:\/\//i.test(form.redirect_url) ? form.redirect_url : undefined;
	const earlierResponse = mineRes?.data;
	// only a form that allows edits reopens the earlier answer; otherwise the
	// earlier response is just proof that this responder already answered
	const editingEarlier = form?.allow_response_update ? earlierResponse : undefined;
	const initialAnswers = useMemo<FormAnswers | undefined>(() => {
		if (editingEarlier?.response) return editingEarlier.response;
		return draftRes?.data ?? undefined;
	}, [draftRes, editingEarlier]);

	// a form can hand the responder to its own page after a successful submit
	useEffect(() => {
		if (formResponseSubmitted && redirectUrl) window.location.replace(redirectUrl);
	}, [formResponseSubmitted, redirectUrl]);

	// the submitted draft is no longer needed, and a pending save must not
	// recreate it after the thank-you screen
	useEffect(() => {
		if (!formResponseSubmitted) return;
		submittedRef.current = true;
		if (saveTimer.current) clearTimeout(saveTimer.current);
		if (!draftToken) return;
		void deleteFormDraft(props.workspaceId, props.formId, draftToken).catch(() => {});
	}, [formResponseSubmitted, draftToken, props.workspaceId, props.formId]);

	useEffect(
		() => () => {
			if (saveTimer.current) clearTimeout(saveTimer.current);
		},
		[]
	);

	const handleAnswersChange = useCallback(
		(answers: FormAnswers) => {
			if (!draftToken) return;
			const hasValue = Object.values(answers).some(
				(value) => value !== '' && value !== undefined && value !== null && !(Array.isArray(value) && value.length === 0)
			);
			if (!hasValue) return;
			if (saveTimer.current) clearTimeout(saveTimer.current);
			saveTimer.current = setTimeout(() => {
				if (submittedRef.current) return;
				saveFormDraft(props.workspaceId, props.formId, draftToken, answers)
					.then(() => setDraftSaved(true))
					.catch(() => {});
			}, 1000);
		},
		[draftToken, props.workspaceId, props.formId]
	);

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
			// the honeypot value must reach the server, which checks it before storing
			const honeypot = typeof formData._hp === 'string' ? formData._hp : '';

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
				} else if (element.name === 'numberInput' || element.name === 'ratingInput') {
					if (value === undefined || value === '') delete formData[name];
					else formData[name] = Number(value);
				} else if (element.name === 'fileUploadInput' && value instanceof File) {
					if (value.size > 0) {
						formData[name] = await uploadFormFile(props.workspaceId, props.formId, value);
					} else {
						// keep an earlier attachment when no replacement was chosen
						const existing = initialAnswers?.[name];
						if (typeof existing === 'string' && existing) formData[name] = existing;
						else delete formData[name];
					}
				}

				// the free-text "Other" choice replaces the placeholder option
				if (element.props.allowOther) {
					if (formData[name] === '__other__') {
						formData[name] = formData[`${name}__other`] ?? '';
					} else if (Array.isArray(formData[name]) && formData[name].includes('__other__')) {
						formData[name] = formData[name].map((item: string) => (item === '__other__' ? (formData[`${name}__other`] ?? '') : item)).filter(Boolean);
					}
					delete formData[`${name}__other`];
				}
			}

			// an answer to a hidden question is stale: do not store or validate it
			for (let i = 0; i < currentFormMeta.length; i++) {
				const name = currentFormMeta[i].props.name as string;
				if (name && !isElementVisible(currentFormMeta[i], formData)) delete formData[name];
			}

			const target = e.target as HTMLFormElement;
			for (let i = 0; i < currentFormMeta.length; i++) {
				const name = currentFormMeta[i].props.name as string;
				if (!name || typeof formData[name] === 'boolean') continue;
				// fields on a page the branch skipped are never asked
				const named = target.elements.namedItem(name);
				const control = (named instanceof Element ? named : (named?.[0] as HTMLElement | undefined)) ?? null;
				if (control?.closest('[data-form-inactive="true"]')) continue;
				const missing =
					formData[name] === undefined ||
					formData[name] === null ||
					formData[name] === '' ||
					(Array.isArray(formData[name]) && formData[name].length === 0);
				if (isElementRequired(currentFormMeta[i], formData) && missing) {
					toast.error(t('"{{label}}" is a required field, it must have a value', { label: currentFormMeta[i].props.label }));
					return;
				}
			}
			delete formData._hp;
			mutate({ response: formData, _hp: honeypot, draft_token: draftToken });
		} catch (err: any) {
			toast.error(err.message || t('Unable to submit response, please try again'));
		}
	}

	function handleCancel(e: MouseEvent<HTMLButtonElement>) {
		e.preventDefault();
		formRef.current?.reset();
	}

	// wait for the draft token and its query: mounting the form before them
	// unmounts it again when the draft loads, wiping what the user typed
	if (isLoading || !draftToken || draftPending || minePending) return <PageLoader />;

	if (!formRes || !formRes.data.active || (!props.loggedIn && !formRes.data.allow_anonymous_responses)) {
		const message = !formRes
			? t('Form not found')
			: !formRes.data.active
				? t('This Form is not accepting responses')
				: t('You need to be logged in to fill this form');
		const needsLogin = !!formRes?.data.active && !props.loggedIn;
		return (
			<div className='flex h-screen flex-col items-center justify-center gap-6 p-4 text-center'>
				<BrandLogo imgClassName='h-16 w-16' />
				<div>
					<label className='text-3xl leading-9 font-bold text-gray-900'>{message}</label>
					<p className='mt-2 text-sm text-gray-500'>{t('If you believe this is a mistake, contact the person who shared this form.')}</p>
				</div>
				<div className='flex flex-col items-center gap-3'>
					{needsLogin ? (
						<Link
							href={`/auth/login?next=${encodeURIComponent(typeof window === 'undefined' ? '' : window.location.pathname + window.location.search)}`}
							className='bg-primary rounded-lg px-6 py-2 text-sm font-medium text-white hover:opacity-90'
						>
							{t('Login')}
						</Link>
					) : null}
					<Link href='/' className='text-primary text-sm underline'>
						{t('Go back home')}
					</Link>
				</div>
			</div>
		);
	}

	return formResponseSubmitted ? (
		<div className='flex h-[calc(100vh-48px)] items-center justify-center'>
			{redirectUrl ? (
				<PageLoader />
			) : (
				<div className='bg-successLight flex items-center gap-4 rounded-lg p-4 px-16'>
					<HandThumbUpIcon className='h-8 w-8 animate-bounce' />
					<h1>{form?.thank_you_message || t('Your response was recorded')}</h1>
				</div>
			)}
		</div>
	) : earlierResponse && !form?.allow_response_update && !form?.allow_multiple_responses ? (
		// say it now instead of after the responder fills the form in again
		<div className='flex h-[calc(100vh-48px)] items-center justify-center p-4 text-center'>
			<div className='bg-successLight flex items-center gap-4 rounded-lg p-4 px-16'>
				<HandThumbUpIcon className='h-8 w-8' />
				<div className='text-start'>
					<h1>{t('You have already responded to this form')}</h1>
					<p className='mt-1 text-sm text-gray-600'>{t('Your earlier response is saved. Contact the person who shared this form to change it.')}</p>
				</div>
			</div>
		</div>
	) : (
		<div className='flex w-full flex-col items-center gap-2'>
			{form?.logo_url ? (
				// eslint-disable-next-line @next/next/no-img-element
				<img src={form.logo_url} alt={form.title} className='max-h-16 max-w-[650px] object-contain' />
			) : null}
			{editingEarlier ? <p className='text-sm text-gray-500'>{t('You are editing your earlier response')}</p> : null}
			{draftSaved && !editingEarlier ? <p className='text-xs text-gray-500'>{t('Draft saved - you can resume later on this device')}</p> : null}
			<FormView
				formRef={formRef}
				type='fill'
				form={form!}
				primaryColor={primaryColor}
				initialAnswers={initialAnswers}
				onAnswersChange={handleAnswersChange}
				editingResponse={!!editingEarlier}
				onSubmitClick={handleSubmit}
				onCancelClick={handleCancel}
			/>
		</div>
	);
};
