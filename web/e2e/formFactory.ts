import { expect, type APIRequestContext } from '@playwright/test';

export type FormElement = { id: string; name: string; props: Record<string, unknown> };

// One heading, one required input and one optional textarea: enough for the
// fill/response/analytics flows without depending on a seeded form's body.
export const sampleFormBody: FormElement[] = [
	{ id: 'e2e-heading', name: 'text', props: { text: 'E2E heading' } },
	{ id: 'e2e-name', name: 'input', props: { name: 'fullName', label: 'Full name', required: true } },
	{ id: 'e2e-feedback', name: 'textareaInput', props: { name: 'feedback', label: 'Feedback' } },
	{ id: 'e2e-subscribe', name: 'togglerInput', props: { name: 'subscribe', label: 'Subscribe to updates' } },
];

export type CreateFormOptions = {
	title: string;
	active?: boolean;
	allowAnonymous?: boolean;
	sendResponseEmail?: boolean;
	body?: FormElement[];
	logoUrl?: string;
	primaryColor?: string;
	thankYouMessage?: string;
	redirectUrl?: string;
	maxResponses?: number;
	oneResponsePerEmail?: boolean;
	allowResponseUpdate?: boolean;
};

// Creates a form through the API and gives it a body. Specs then drive the
// real designer/preview/fill/response pages for that form, so mutations never
// touch the seeded sample form shared by the rest of the suite.
export async function createForm(api: APIRequestContext, workspaceId: string, options: CreateFormOptions): Promise<string> {
	const response = await api.post(`/api/${workspaceId}/forms/create`, {
		data: {
			title: options.title,
			description: 'created by the E2E suite',
			active: options.active ?? true,
			allow_anonymous_responses: options.allowAnonymous ?? true,
			allow_multiple_responses: true,
			send_response_email: options.sendResponseEmail ?? false,
			submit_text: 'Send response',
			cancel_text: 'Clear form',
			form_body: options.body ?? sampleFormBody,
			...(options.logoUrl ? { logo_url: options.logoUrl } : {}),
			...(options.primaryColor ? { primary_color: options.primaryColor } : {}),
			...(options.thankYouMessage ? { thank_you_message: options.thankYouMessage } : {}),
			...(options.redirectUrl ? { redirect_url: options.redirectUrl } : {}),
			...(options.maxResponses !== undefined ? { max_responses: options.maxResponses } : {}),
			...(options.oneResponsePerEmail ? { one_response_per_email: options.oneResponsePerEmail } : {}),
			...(options.allowResponseUpdate ? { allow_response_update: options.allowResponseUpdate } : {}),
		},
	});
	expect(response.status(), `create form ${options.title}`).toBe(200);
	return (await response.json()).data as string;
}

export async function setFormBody(api: APIRequestContext, workspaceId: string, formId: string, formBody: FormElement[]) {
	const response = await api.post(`/api/${workspaceId}/forms/${formId}/update-form-body`, { data: { form_body: formBody } });
	expect(response.status(), `update body of form ${formId}`).toBe(200);
}

export async function deleteForm(api: APIRequestContext, workspaceId: string, formId: string) {
	await api.post(`/api/${workspaceId}/forms/delete/${formId}`);
}
