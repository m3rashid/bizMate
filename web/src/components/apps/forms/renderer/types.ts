import {
	codeProps,
	linkProps,
	imageProps,
	inputProps,
	textProps,
	radioInputProps,
	selectInputProps,
	togglerInputProps,
	textAreaInputProps,
	phoneNumberInputProps,
	dateInputProps,
	multiSelectInputProps,
	numberInputProps,
	ratingInputProps,
	fileUploadInputProps,
	hiddenInputProps,
	sectionHeadingProps,
	dividerProps,
	pageBreakProps,
} from '@/components/apps/forms/renderer/exposedProps';
import { Option } from '@/utils/types';
import { FC, PropsWithChildren, SVGProps } from 'react';

type GetProps<T> = Record<keyof T, any>;
export type SupportedWidget =
	| { name: 'input'; props: GetProps<typeof inputProps> }
	| { name: 'textareaInput'; props: GetProps<typeof textAreaInputProps> }
	| { name: 'phoneNumberInput'; props: GetProps<typeof phoneNumberInputProps> }
	| { name: 'image'; props: GetProps<typeof imageProps> }
	| { name: 'link'; props: GetProps<typeof linkProps> }
	| { name: 'text'; props: GetProps<typeof textProps> }
	| { name: 'code'; props: GetProps<typeof codeProps> }
	| { name: 'togglerInput'; props: GetProps<typeof togglerInputProps> }
	| { name: 'singleSelectInput'; props: GetProps<typeof selectInputProps> }
	| { name: 'radioInput'; props: GetProps<typeof radioInputProps> }
	| { name: 'dateInput'; props: GetProps<typeof dateInputProps> }
	| { name: 'multiSelectInput'; props: GetProps<typeof multiSelectInputProps> }
	| { name: 'numberInput'; props: GetProps<typeof numberInputProps> }
	| { name: 'ratingInput'; props: GetProps<typeof ratingInputProps> }
	| { name: 'fileUploadInput'; props: GetProps<typeof fileUploadInputProps> }
	| { name: 'hiddenInput'; props: GetProps<typeof hiddenInputProps> }
	| { name: 'sectionHeading'; props: GetProps<typeof sectionHeadingProps> }
	| { name: 'divider'; props: GetProps<typeof dividerProps> }
	| { name: 'pageBreak'; props: GetProps<typeof pageBreakProps> }
	// these items are not for showing in left sidebar, just helper components
	| { name: 'selectListInput'; props: any }
	| { name: 'pageSection'; props: any };

export type SupportedWidgetName = SupportedWidget['name'];

export type FormElementType = SupportedWidget & {
	id: string;
	children?: FormElementType[];
	renderChildren?: any;
	render?: (field: any) => FC<PropsWithChildren>;
};

export type FormRenderProps = {
	formBody: FormElementType[];
	className?: string;
};

export type FormBuilder = FC<FormRenderProps> & {
	register: (widgetName: SupportedWidgetName, widget: any, fieldTransformer?: (field?: any) => any) => void;
	useForceUpdate: () => () => void;
};

export type WidgetGroup = 'inputs' | 'content' | 'layout';

export type SupportedWidgetsArray = Array<SupportedWidget & { label: string; icon?: FC<SVGProps<SVGSVGElement>>; group: WidgetGroup }>;

export type SupportedValues = 'string' | 'textarea' | 'number' | 'boolean' | 'richText' | Array<string | Option> | 'selectOptions' | 'children';
export type Props = Record<string, [boolean, string, SupportedValues]>; // [required, description, supportedValues]
