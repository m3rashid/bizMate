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
			className='hover:border-primary hover:text-primary focus-visible:outline-primary flex cursor-pointer flex-col items-center justify-center gap-0.5 rounded-md border border-white bg-white p-1.5 text-gray-800 shadow-xs hover:font-semibold focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2'
		>
			{props.icon ? <props.icon className='h-5 w-5' /> : null}
			<h3 className='mx-0 block text-center text-xs text-gray-600 select-none'>{t(props.label)}</h3>
		</button>
	);
}
