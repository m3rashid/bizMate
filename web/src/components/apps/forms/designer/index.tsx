'use client';

import { useGetSingleFormById } from '@/api/forms/client';
import { FormDesignerCore } from '@/components/apps/forms/designer/designerCore';
import { LogicPreview } from '@/components/apps/forms/designer/logicPreview';
import { FormWidgetItem } from '@/components/apps/forms/designer/formWidgetItem';
import { RightSidebar } from '@/components/apps/forms/designer/rightSidebar';
import { FormDesignerTopBar } from '@/components/apps/forms/designer/topBar';
import { supportedWidgets } from '@/components/apps/forms/renderer/constants';
import { WidgetGroup } from '@/components/apps/forms/renderer/types';
import { PageLoader } from '@/components/lib/loaders';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { FormDesignerProvider, useFormDesigner } from '@/hooks/formDesigner';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { Form } from '@/utils/types';
import { closestCorners, DndContext, KeyboardSensor, PointerSensor, useSensor, useSensors } from '@dnd-kit/core';
import { sortableKeyboardCoordinates } from '@dnd-kit/sortable';
import ArrowLeftIcon from '@heroicons/react/24/outline/ArrowLeftIcon';
import FaceFrownIcon from '@heroicons/react/24/outline/FaceFrownIcon';
import Link from '@/compat/link';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';

const widgetGroups: { id: WidgetGroup; label: string }[] = [
	{ id: 'inputs', label: 'Inputs' },
	{ id: 'content', label: 'Content' },
	{ id: 'layout', label: 'Layout' },
];

export type FormDesignerComponentProps = {
	formId: string;
	workspaceId: string;
};
export function FormDesignerComponent(props: FormDesignerComponentProps) {
	const { t } = useTranslation();
	const { hasPermission } = usePermission();
	const { data: formRes, isPending } = useGetSingleFormById(props.workspaceId, props.formId);

	if (!hasPermission('form', PERMISSION_UPDATE)) return <UnAuthorizedPage />;

	if (isPending) return <PageLoader />;

	if (!formRes) {
		return (
			<div className='flex h-full items-center justify-center'>
				<div className='flex flex-col items-center'>
					<FaceFrownIcon className='h-10 w-10 text-gray-500' />
					<p className='text-gray-500'>{t('Unable to fetch form data')}</p>
				</div>
			</div>
		);
	}

	return (
		<FormDesignerProvider key={formRes.data.id}>
			<FormDesignerComponentInner {...formRes.data} />
		</FormDesignerProvider>
	);
}

export function FormDesignerComponentInner(form: Form) {
	const { t } = useTranslation();
	const { handleDragEnd, __setInitialFormBody } = useFormDesigner();

	useEffect(() => {
		__setInitialFormBody(form.form_body, form.cancel_text ?? '', form.submit_text ?? '');
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, []);

	const sensors = useSensors(
		// a plain click must select, not start a drag: only move after 8px
		useSensor(PointerSensor, { activationConstraint: { distance: 8 } }),
		useSensor(KeyboardSensor, {
			coordinateGetter: sortableKeyboardCoordinates,
		})
	);

	return (
		<DndContext sensors={sensors} collisionDetection={closestCorners} onDragEnd={handleDragEnd}>
			<div className='@vlg:flex-row @vlg:overflow-hidden flex h-full flex-col overflow-auto'>
				<div className='@vlg:max-w-72 @vlg:min-w-64 w-full shrink-0 overflow-y-auto bg-gray-100 p-2.5 drop-shadow-xs'>
					<Link
						href={`/app/${form.workspace_id}/forms`}
						className='hover:text-primary mb-2 inline-flex items-center gap-1 rounded-md px-1.5 py-1 text-sm font-medium text-gray-600 hover:bg-white'
					>
						<ArrowLeftIcon className='h-4 w-4' />
						{t('Back to Forms')}
					</Link>
					{widgetGroups.map((group) => (
						<details key={group.id} open={group.id === 'inputs'} className='mb-2 rounded-md bg-white/70 px-2 py-1'>
							<summary className='cursor-pointer py-1 text-sm font-semibold text-gray-700 select-none'>{t(group.label)}</summary>
							<div className='mt-1 grid grid-cols-2 gap-2'>
								{supportedWidgets
									.filter((widgetConfig) => widgetConfig.group === group.id)
									.map((widgetConfig) => (
										<FormWidgetItem key={widgetConfig.name} {...widgetConfig} />
									))}
							</div>
						</details>
					))}
				</div>

				<div className='flex min-w-0 flex-1 flex-col items-center overflow-hidden bg-white p-3 pb-8 hover:overflow-auto'>
					<FormDesignerTopBar workspaceId={form.workspace_id} formId={form.id} />
					<FormDesignerCore />
					<LogicPreview />
				</div>

				<RightSidebar />
			</div>
		</DndContext>
	);
}
