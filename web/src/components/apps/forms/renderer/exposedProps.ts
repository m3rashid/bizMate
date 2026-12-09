import { Props } from '@/components/apps/forms/renderer/types';
import { textTypes } from '@/components/lib/extras';

export const phoneNumberInputProps: Props = {
	name: [true, 'Name of the input element', 'string'],
	label: [true, 'Label of this field', 'string'],
	required: [false, 'It is required by the user to fill this field', 'boolean'],
	descriptionText: [false, 'Describe more about this field', 'string'],
};

export const inputProps: Props = {
	name: [true, 'Name of the input element', 'string'],
	label: [true, 'Label of this field', 'string'],
	type: [true, 'Type of the input field', ['text', 'color', 'email', 'number', 'password', 'tel', 'url']],
	required: [false, 'It is required by the user to fill this field', 'boolean'],
	descriptionText: [false, 'Describe more about this field', 'string'],
	minLength: [false, 'Minimum number of characters', 'number'],
	maxLength: [false, 'Maximum number of characters', 'number'],
	pattern: [false, 'Regular expression the answer must match', 'string'],
};

export const textAreaInputProps: Props = {
	name: [true, 'Name of the input element', 'string'],
	label: [true, 'Label of this field', 'string'],
	required: [false, 'It is required by the user to fill this field', 'boolean'],
	descriptionText: [false, 'Describe more about this field', 'string'],
	minLength: [false, 'Minimum number of characters', 'number'],
	maxLength: [false, 'Maximum number of characters', 'number'],
	pattern: [false, 'Regular expression the answer must match', 'string'],
};

export const selectInputProps: Props = {
	name: [true, 'Name of the input field', 'string'],
	label: [true, 'Label of this field', 'string'],
	shuffle: [false, 'Shuffle the options for each form', 'boolean'],
	required: [false, 'It is required by the user to fill this field', 'boolean'],
	descriptionText: [false, 'Describe more about this field', 'string'],
	options: [false, 'Options for this select field', 'selectOptions'],
};

export const radioInputProps: Props = {
	name: [true, 'Name of the input field', 'string'],
	label: [true, 'Label of this field', 'string'],
	shuffle: [false, 'Shuffle the options for each form', 'boolean'],
	required: [false, 'It is required by the user to fill this field', 'boolean'],
	descriptionText: [false, 'Describe more about this field', 'string'],
	options: [false, 'Options for this select field', 'selectOptions'],
};

export const dateInputProps: Props = {
	name: [true, 'Name of the date field', 'string'],
	label: [true, 'Label of this field', 'string'],
	required: [false, 'It is required by the user to fill this field', 'boolean'],
	descriptionText: [false, 'Describe more about this field', 'string'],
	minDate: [false, 'Earliest accepted date (YYYY-MM-DD)', 'string'],
	maxDate: [false, 'Latest accepted date (YYYY-MM-DD)', 'string'],
};

export const multiSelectInputProps: Props = {
	name: [true, 'Name of the input field', 'string'],
	label: [true, 'Label of this field', 'string'],
	shuffle: [false, 'Shuffle the options for each form', 'boolean'],
	required: [false, 'It is required by the user to fill this field', 'boolean'],
	descriptionText: [false, 'Describe more about this field', 'string'],
	options: [false, 'Options for this select field', 'selectOptions'],
	minSelections: [false, 'Minimum number of selected options', 'number'],
	maxSelections: [false, 'Maximum number of selected options', 'number'],
};

export const numberInputProps: Props = {
	name: [true, 'Name of the input field', 'string'],
	label: [true, 'Label of this field', 'string'],
	required: [false, 'It is required by the user to fill this field', 'boolean'],
	descriptionText: [false, 'Describe more about this field', 'string'],
	min: [false, 'Minimum accepted value', 'number'],
	max: [false, 'Maximum accepted value', 'number'],
};

export const ratingInputProps: Props = {
	name: [true, 'Name of the input field', 'string'],
	label: [true, 'Label of this field', 'string'],
	required: [false, 'It is required by the user to fill this field', 'boolean'],
	descriptionText: [false, 'Describe more about this field', 'string'],
	max: [false, 'Number of stars (defaults to 5)', 'number'],
};

export const fileUploadInputProps: Props = {
	name: [true, 'Name of the input field', 'string'],
	label: [true, 'Label of this field', 'string'],
	required: [false, 'It is required by the user to fill this field', 'boolean'],
	descriptionText: [false, 'Describe more about this field', 'string'],
	accept: [false, 'Accepted file types, e.g. image/*,.pdf', 'string'],
	maxSizeMb: [false, 'Maximum file size in MB (defaults to 10)', 'number'],
};

export const hiddenInputProps: Props = {
	name: [true, 'Name of the hidden field', 'string'],
	value: [false, 'Value submitted with the form', 'string'],
};

export const sectionHeadingProps: Props = {
	text: [true, 'Heading text', 'string'],
	description: [false, 'Supporting text under the heading', 'string'],
};

export const dividerProps: Props = {};

export const pageBreakProps: Props = {
	title: [false, 'Title of this page', 'string'],
	nextText: [false, 'Text on the next button', 'string'],
	previousText: [false, 'Text on the previous button', 'string'],
};

export const imageProps: Props = {
	src: [true, 'URL of the image you want to show', 'string'],
};

export const linkProps: Props = {
	href: [true, 'Link of the asset you want to open', 'string'],
	text: [true, 'Text you want to show for the link', 'string'],
	target: [false, 'Where should the link open: _blank(new tab), _self(same tab)', ['_blank', '_self']],
};

export const textProps: Props = {
	text: [false, 'Text you want to show', 'string'],
	type: [false, 'Type of heading', textTypes as any],
};

export const codeProps: Props = {
	code: [false, 'Code you want to show', 'textarea'],
};

export const togglerInputProps: Props = {
	name: [true, 'Name of the input element', 'string'],
	label: [true, 'Label of this field', 'string'],
	required: [false, 'It is required by the user to fill this field', 'boolean'],
	descriptionText: [false, 'Describe more about this field', 'string'],
};
