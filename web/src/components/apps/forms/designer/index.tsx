'use client';

import { useGetSingleFormById } from '@/api/forms/client';
import { FormDesignerCore } from '@/components/apps/forms/designer/designerCore';
import { FormWidgetItem } from '@/components/apps/forms/designer/formWidgetItem';
import { RightSidebar } from '@/components/apps/forms/designer/rightSidebar';
import { FormDesignerTopBar } from '@/components/apps/forms/designer/topBar';
import { supportedWidgets } from '@/components/apps/forms/renderer/constants';
import { PageLoader } from '@/components/lib/loaders';
import { UnAuthorizedPage } from '@/components/lib/notFound';
import { FormDesignerProvider, useFormDesigner } from '@/hooks/formDesigner';
import { usePermission } from '@/hooks/permission';
import { PERMISSION_UPDATE } from '@/utils/constants';
import { Form } from '@/utils/types';
import { closestCorners, DndContext, KeyboardSensor, PointerSensor, useSensor, useSensors } from '@dnd-kit/core';
import { sortableKeyboardCoordinates } from '@dnd-kit/sortable';
import FaceFrownIcon from '@heroicons/react/24/outline/FaceFrownIcon';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { toast } from 'sonner';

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
		<FormDesignerProvider>
			<FormDesignerComponentInner {...formRes.data} />
		</FormDesignerProvider>
	);
}

export function FormDesignerComponentInner(form: Form) {
	const { t } = useTranslation();
	const { handleDragEnd, __setInitialFormBody, formBody, setFormDesigner } = useFormDesigner();
	const draftKey = `bizmate-form-designer-${form.id}`;

	useEffect(() => {
		__setInitialFormBody(form.form_body, form.cancel_text, form.submit_text);
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, []);

	// restore an autosaved draft after the server body is in place
	useEffect(() => {
		const saved = window.localStorage.getItem(draftKey);
		if (!saved) return;
		try {
			const parsed = JSON.parse(saved);
			if (Array.isArray(parsed) && parsed.length > 0 && JSON.stringify(parsed) !== JSON.stringify(form.form_body)) {
				setFormDesigner((prev) => ({ ...prev, formBody: parsed }));
				toast.info(t('Restored the unsaved draft'));
			}
		} catch {
			window.localStorage.removeItem(draftKey);
		}
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, []);

	// keep the draft fresh so a closed tab does not lose edits
	useEffect(() => {
		const timer = setTimeout(() => window.localStorage.setItem(draftKey, JSON.stringify(formBody)), 500);
		return () => clearTimeout(timer);
	}, [draftKey, formBody]);

	const sensors = useSensors(
		// a plain click must select, not start a drag: only move after 8px
		useSensor(PointerSensor, { activationConstraint: { distance: 8 } }),
		useSensor(KeyboardSensor, {
			coordinateGetter: sortableKeyboardCoordinates,
		})
	);

	return (
		<DndContext sensors={sensors} collisionDetection={closestCorners} onDragEnd={handleDragEnd}>
			<div className='flex h-full flex-col overflow-auto lg:flex-row lg:overflow-hidden'>
				<div className='w-full shrink-0 overflow-y-auto bg-gray-100 p-2.5 drop-shadow-sm lg:min-w-64 lg:max-w-72'>
					<div className='grid grid-cols-2 gap-2'>
						{supportedWidgets.map((widgetConfig) => (
							<FormWidgetItem key={widgetConfig.name} {...widgetConfig} />
						))}
					</div>
				</div>

				<div className='flex min-w-0 flex-1 flex-col items-center overflow-hidden bg-white p-3 pb-8 hover:overflow-auto'>
					<FormDesignerTopBar workspaceId={form.workspace_id} formId={form.id} />
					<FormDesignerCore />
				</div>

				<RightSidebar />
			</div>
		</DndContext>
	);
}
