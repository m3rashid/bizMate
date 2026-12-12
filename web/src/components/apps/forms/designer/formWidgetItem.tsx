import { SupportedWidgetsArray } from '@/components/apps/forms/renderer/types';
import { useFormDesigner } from '@/hooks/formDesigner';
import { useTranslation } from 'react-i18next';

type FormWidgetItemProps = SupportedWidgetsArray[number] & {};

export function FormWidgetItem(props: FormWidgetItemProps) {
	const { t } = useTranslation();
	const { insertNewNode } = useFormDesigner();

	return (
		<button
			type='button'
			onClick={() => insertNewNode(props)}
			className='flex cursor-pointer flex-col items-center justify-center gap-0.5 rounded-md border border-white bg-white p-1.5 text-gray-800 shadow-sm hover:border-primary hover:font-semibold hover:text-primary focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary'
		>
			{props.icon ? <props.icon className='h-5 w-5' /> : null}
			<h3 className='mx-0 block select-none text-center text-xs text-gray-600'>{t(props.label)}</h3>
		</button>
	);
}
