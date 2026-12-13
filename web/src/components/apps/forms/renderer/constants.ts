import {
	codeProps,
	linkProps,
	textProps,
	imageProps,
	inputProps,
	dateInputProps,
	radioInputProps,
	selectInputProps,
	togglerInputProps,
	textAreaInputProps,
	phoneNumberInputProps,
	multiSelectInputProps,
	numberInputProps,
	ratingInputProps,
	fileUploadInputProps,
	hiddenInputProps,
	sectionHeadingProps,
	dividerProps,
	pageBreakProps,
} from '@/components/apps/forms/renderer/exposedProps';
import { SupportedWidgetsArray } from '@/components/apps/forms/renderer/types';
import AdjustmentsVerticalIcon from '@heroicons/react/24/outline/AdjustmentsVerticalIcon';
import ArrowUpTrayIcon from '@heroicons/react/24/outline/ArrowUpTrayIcon';
import Bars2Icon from '@heroicons/react/24/outline/Bars2Icon';
import Bars3BottomLeftIcon from '@heroicons/react/24/outline/Bars3BottomLeftIcon';
import Bars3CenterLeftIcon from '@heroicons/react/24/outline/Bars3CenterLeftIcon';
import CalendarDaysIcon from '@heroicons/react/24/outline/CalendarDaysIcon';
import CodeBracketIcon from '@heroicons/react/24/outline/CodeBracketIcon';
import EyeSlashIcon from '@heroicons/react/24/outline/EyeSlashIcon';
import HashtagIcon from '@heroicons/react/24/outline/HashtagIcon';
import LinkIcon from '@heroicons/react/24/outline/LinkIcon';
import ListBulletIcon from '@heroicons/react/24/outline/ListBulletIcon';
import MinusIcon from '@heroicons/react/24/outline/MinusIcon';
import ArrowsRightLeftIcon from '@heroicons/react/24/outline/ArrowsRightLeftIcon';
import PhoneIcon from '@heroicons/react/24/outline/PhoneIcon';
import PhotoIcon from '@heroicons/react/24/outline/PhotoIcon';
import StarIcon from '@heroicons/react/24/outline/StarIcon';

export const supportedWidgets: SupportedWidgetsArray = [
	{ name: 'text', props: textProps, label: 'Text', icon: Bars3BottomLeftIcon, group: 'content' },
	{ name: 'sectionHeading', props: sectionHeadingProps, label: 'Section Heading', icon: Bars3BottomLeftIcon, group: 'content' },
	{ name: 'divider', props: dividerProps, label: 'Divider', icon: MinusIcon, group: 'content' },
	{ name: 'togglerInput', props: togglerInputProps, label: 'Toggle Input', icon: AdjustmentsVerticalIcon, group: 'inputs' },
	{ name: 'dateInput', props: dateInputProps, label: 'Date Input', icon: CalendarDaysIcon, group: 'inputs' },
	{ name: 'input', props: inputProps, label: 'Text Input', icon: Bars2Icon, group: 'inputs' },
	{ name: 'numberInput', props: numberInputProps, label: 'Number Input', icon: HashtagIcon, group: 'inputs' },
	{ name: 'textareaInput', props: textAreaInputProps, label: 'Text Area Input', icon: Bars3CenterLeftIcon, group: 'inputs' },
	{ name: 'phoneNumberInput', props: phoneNumberInputProps, label: 'Phone No. Input', icon: PhoneIcon, group: 'inputs' },
	{ name: 'image', props: imageProps, label: 'Image', icon: PhotoIcon, group: 'content' },
	{ name: 'link', props: linkProps, label: 'Link', icon: LinkIcon, group: 'content' },
	{ name: 'code', props: codeProps, label: 'Code', icon: CodeBracketIcon, group: 'content' },
	{ name: 'singleSelectInput', props: selectInputProps, label: 'Single Select Input', icon: Bars2Icon, group: 'inputs' },
	{ name: 'multiSelectInput', props: multiSelectInputProps, label: 'Multi Select Input', icon: ListBulletIcon, group: 'inputs' },
	{ name: 'radioInput', props: radioInputProps, label: 'Radio Input', icon: Bars2Icon, group: 'inputs' },
	{ name: 'ratingInput', props: ratingInputProps, label: 'Rating Input', icon: StarIcon, group: 'inputs' },
	{ name: 'fileUploadInput', props: fileUploadInputProps, label: 'File Upload', icon: ArrowUpTrayIcon, group: 'inputs' },
	{ name: 'hiddenInput', props: hiddenInputProps, label: 'Hidden Field', icon: EyeSlashIcon, group: 'inputs' },
	{ name: 'pageBreak', props: pageBreakProps, label: 'Page Break', icon: ArrowsRightLeftIcon, group: 'layout' },
];
