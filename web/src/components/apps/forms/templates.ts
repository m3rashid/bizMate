import { FormElementType, SupportedWidgetName } from '@/components/apps/forms/renderer/types';

export type FormTemplate = { name: string; description: string; body: FormElementType[] };

function field(id: string, name: SupportedWidgetName, props: Record<string, unknown>): FormElementType {
	return { id, name, props } as FormElementType;
}

// Ready-made starting points: each body is a valid form the designer can edit.
export const formTemplates: FormTemplate[] = [
	{
		name: 'Contact us',
		description: 'Name, email and message.',
		body: [
			field('contact-heading', 'sectionHeading', { text: 'Contact us', description: 'We usually reply within a day.' }),
			field('contact-name', 'input', { name: 'name', label: 'Your name', required: true }),
			field('contact-email', 'input', { name: 'email', label: 'Email', type: 'email', required: true }),
			field('contact-message', 'textareaInput', { name: 'message', label: 'Message', required: true }),
		],
	},
	{
		name: 'Feedback',
		description: 'A rating and what to improve.',
		body: [
			field('feedback-heading', 'sectionHeading', { text: 'Share your feedback' }),
			field('feedback-rating', 'ratingInput', { name: 'rating', label: 'How was your experience?', max: 5, required: true }),
			field('feedback-text', 'textareaInput', { name: 'feedback', label: 'What can we improve?' }),
		],
	},
	{
		name: 'NPS survey',
		description: 'How likely are you to recommend us.',
		body: [
			field('nps-heading', 'sectionHeading', { text: 'One quick question' }),
			field('nps-score', 'ratingInput', { name: 'score', label: 'How likely are you to recommend us?', max: 10, required: true }),
			field('nps-reason', 'textareaInput', { name: 'reason', label: 'What is the main reason for your score?' }),
		],
	},
	{
		name: 'Job application',
		description: 'Candidate details and resume.',
		body: [
			field('job-heading', 'sectionHeading', { text: 'Apply for this role' }),
			field('job-name', 'input', { name: 'name', label: 'Full name', required: true }),
			field('job-email', 'input', { name: 'email', label: 'Email', type: 'email', required: true }),
			field('job-phone', 'phoneNumberInput', { name: 'phone', label: 'Phone' }),
			field('job-experience', 'numberInput', { name: 'experience', label: 'Years of experience', min: 0, max: 60 }),
			field('job-resume', 'fileUploadInput', { name: 'resume', label: 'Resume', accept: '.pdf,.doc,.docx', required: true }),
			field('job-cover', 'textareaInput', { name: 'cover', label: 'Why do you want this role?' }),
		],
	},
	{
		name: 'Onboarding',
		description: 'Learn about a new teammate.',
		body: [
			field('onboarding-heading', 'sectionHeading', { text: 'Welcome aboard', description: 'Tell us a little about yourself.' }),
			field('onboarding-name', 'input', { name: 'name', label: 'Full name', required: true }),
			field('onboarding-start', 'dateInput', { name: 'start_date', label: 'Start date' }),
			field('onboarding-teams', 'multiSelectInput', {
				name: 'teams',
				label: 'Teams you will work with',
				options: ['Engineering', 'Design', 'Sales', 'Support'],
			}),
			field('onboarding-goals', 'textareaInput', { name: 'goals', label: 'What do you want to learn first?' }),
		],
	},
	{
		name: 'RSVP',
		description: 'Who is coming and with how many guests.',
		body: [
			field('rsvp-heading', 'sectionHeading', { text: 'You are invited' }),
			field('rsvp-name', 'input', { name: 'name', label: 'Your name', required: true }),
			field('rsvp-attending', 'radioInput', { name: 'attending', label: 'Will you attend?', required: true, options: ['Yes', 'No'] }),
			field('rsvp-guests', 'numberInput', { name: 'guests', label: 'Guests', min: 0, max: 10 }),
			field('rsvp-notes', 'textareaInput', { name: 'notes', label: 'Dietary notes' }),
		],
	},
	{
		name: 'Bug report',
		description: 'What broke and how to reproduce it.',
		body: [
			field('bug-heading', 'sectionHeading', { text: 'Report a bug' }),
			field('bug-title', 'input', { name: 'title', label: 'Short summary', required: true }),
			field('bug-severity', 'singleSelectInput', {
				name: 'severity',
				label: 'Severity',
				required: true,
				options: ['Low', 'Medium', 'High', 'Critical'],
			}),
			field('bug-steps', 'textareaInput', { name: 'steps', label: 'Steps to reproduce', required: true }),
			field('bug-screenshot', 'fileUploadInput', { name: 'screenshot', label: 'Screenshot', accept: 'image/*' }),
		],
	},
	{
		name: 'Customer intake',
		description: 'Qualify a new customer request.',
		body: [
			field('intake-heading', 'sectionHeading', { text: 'Tell us about your company' }),
			field('intake-company', 'input', { name: 'company', label: 'Company', required: true }),
			field('intake-email', 'input', { name: 'email', label: 'Work email', type: 'email', required: true }),
			field('intake-services', 'multiSelectInput', {
				name: 'services',
				label: 'What do you need?',
				options: ['Forms', 'Calendar', 'Tasks', 'Automation'],
			}),
			field('intake-budget', 'numberInput', { name: 'budget', label: 'Budget', min: 0 }),
			field('intake-goals', 'textareaInput', { name: 'goals', label: 'What are you trying to solve?' }),
		],
	},
	{
		name: 'Event registration',
		description: 'Sign people up for an event.',
		body: [
			field('event-heading', 'sectionHeading', { text: 'Register for the event' }),
			field('event-name', 'input', { name: 'name', label: 'Full name', required: true }),
			field('event-email', 'input', { name: 'email', label: 'Email', type: 'email', required: true }),
			field('event-ticket', 'radioInput', { name: 'ticket', label: 'Ticket', required: true, options: ['General', 'VIP'] }),
			field('event-sessions', 'multiSelectInput', { name: 'sessions', label: 'Sessions', options: ['Opening keynote', 'Workshops', 'Networking'] }),
			field('event-date', 'dateInput', { name: 'arrival', label: 'Arrival date' }),
		],
	},
	{
		name: 'Support intake',
		description: 'Route a support request with conditional questions.',
		body: [
			field('support-heading', 'sectionHeading', { text: 'How can we help?' }),
			field('support-name', 'input', { name: 'name', label: 'Your name', required: true }),
			field('support-email', 'input', { name: 'email', label: 'Email', type: 'email', required: true }),
			field('support-kind', 'radioInput', { name: 'kind', label: 'What is this about?', required: true, options: ['Billing', 'Shipping', 'Praise'] }),
			field('support-order', 'input', {
				name: 'order_number',
				label: 'Order number',
				required: true,
				logic: {
					show: {
						match: 'all',
						groups: [
							{
								match: 'any',
								conditions: [
									{ field: 'kind', operator: 'equals', value: 'Billing' },
									{ field: 'kind', operator: 'equals', value: 'Shipping' },
								],
							},
						],
					},
				},
			}),
			field('support-amount', 'numberInput', { name: 'amount', label: 'Amount involved', min: 0 }),
			field('support-reason', 'textareaInput', {
				name: 'reason',
				label: 'What happened?',
				logic: { require: { match: 'all', groups: [{ match: 'all', conditions: [{ field: 'amount', operator: 'gt', value: 100 }] }] } },
			}),
			field('support-notes', 'textareaInput', { name: 'notes', label: 'Anything else?' }),
		],
	},
];
