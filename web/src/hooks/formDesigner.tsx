'use client';

import { getDefaultFormBody } from '@/components/apps/forms/defaultFormBody';
import { supportedWidgets } from '@/components/apps/forms/renderer/constants';
import { FormElementType, Props } from '@/components/apps/forms/renderer/types';
import { generateRandomString } from '@/utils/helpers';
import { DragEndEvent, UniqueIdentifier } from '@dnd-kit/core';
import { arrayMove } from '@dnd-kit/sortable';
import { createContext, Dispatch, PropsWithChildren, SetStateAction, useContext, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';

const propsNodeNotSelected: Props = {
	cancelText: [true, 'Text on the cancel button', 'string'],
	submitText: [true, 'Text on the submit button', 'string'],
};

export type FormDesignerType = 'header' | 'body';
export type FormDesigner = {
	rootProps: {
		submitText: string;
		cancelText: string;
	};
	formBody: FormElementType[];
	selectedNode: FormElementType | null;
};

const formDesignerDefaultState: FormDesigner = {
	formBody: [],
	selectedNode: null,
	rootProps: {
		cancelText: 'Back',
		submitText: 'Next',
	},
};

type FormDesignerContextType = {
	state: FormDesigner;
	setState: Dispatch<SetStateAction<FormDesigner>>;
	past: FormDesigner[];
	setPast: Dispatch<SetStateAction<FormDesigner[]>>;
	future: FormDesigner[];
	setFuture: Dispatch<SetStateAction<FormDesigner[]>>;
};

const FormDesignerContext = createContext<FormDesignerContextType | null>(null);

export function FormDesignerProvider(props: PropsWithChildren) {
	const [state, setState] = useState<FormDesigner>(formDesignerDefaultState);
	// undo/redo live beside the state so every consumer shares one history
	const [past, setPast] = useState<FormDesigner[]>([]);
	const [future, setFuture] = useState<FormDesigner[]>([]);

	return <FormDesignerContext.Provider value={{ state, setState, past, setPast, future, setFuture }}>{props.children}</FormDesignerContext.Provider>;
}

export function useFormDesigner() {
	const { t } = useTranslation();
	const context = useContext(FormDesignerContext);
	if (!context) throw new Error('useFormDesigner must be used within FormDesignerProvider');
	const { state, setState: setFormDesigner, past, setPast, future, setFuture } = context;
	const { formBody, selectedNode, rootProps } = state;
	const defaultFormDesignerFormBody = getDefaultFormBody(t);
	// the settings panel applies on every keystroke: coalesce a typing burst into one undo step
	const lastPropEdit = useRef(0);

	function __setInitialFormBody(formBody: FormElementType[], cancelText: string, submitText: string) {
		if (formBody.length !== 0) {
			setFormDesigner((prev) => ({
				...prev,
				formBody: prev.formBody.length === 0 ? formBody : prev.formBody,
				rootProps: { cancelText, submitText },
			}));
		} else {
			setFormDesigner((prev) => ({
				...prev,
				formBody: prev.formBody.length === 0 ? defaultFormDesignerFormBody : prev.formBody,
				rootProps: { cancelText, submitText },
			}));
		}
	}

	function pushHistory() {
		setPast((prev) => [...prev.slice(-49), state]);
		setFuture([]);
	}

	function undo() {
		if (past.length === 0) return;
		const previous = past[past.length - 1];
		setPast(past.slice(0, -1));
		setFuture([state, ...future]);
		setFormDesigner(previous);
	}

	function redo() {
		if (future.length === 0) return;
		const next = future[0];
		setFuture(future.slice(1));
		setPast([...past, state]);
		setFormDesigner(next);
	}

	function getTaskPosition(formBody: FormElementType[], id: string | UniqueIdentifier): number {
		return formBody.findIndex((el) => el.id === id);
	}

	function handleDragEnd(e: DragEndEvent) {
		if (!e.over || e.active.id === e.over.id) return;
		pushHistory();
		setFormDesigner((prev) => {
			if (!e.over) return prev;
			const source = getTaskPosition(prev.formBody, e.active.id);
			const destination = getTaskPosition(prev.formBody, e.over.id);
			return { ...prev, formBody: arrayMove(prev.formBody, source, destination) };
		});
	}

	function insertNewNode(newNode: Omit<FormElementType, 'id'>) {
		pushHistory();
		const node: FormElementType = { ...newNode, props: {}, id: generateRandomString() };
		const widget = supportedWidgets.find((w) => w.name === newNode.name);
		const defaultProps: Record<string, any> = { label: t(widget?.label ?? newNode.name) };
		if (widget && 'name' in widget.props) {
			const sameTypeCount = formBody.filter((n) => n.name === newNode.name).length + 1;
			defaultProps.name = `${newNode.name}_${sameTypeCount}`;
		}
		if (newNode.name === 'singleSelectInput' || newNode.name === 'radioInput' || newNode.name === 'multiSelectInput') defaultProps.options = [];
		node.props = { ...node.props, ...defaultProps };
		setFormDesigner((prev) => ({ ...prev, selectedNode: node, formBody: [...prev.formBody, node] }));
	}

	function duplicateNode(nodeId: string) {
		const source = formBody.find((node) => node.id === nodeId);
		if (!source) return;
		pushHistory();
		const copy: FormElementType = { ...source, id: generateRandomString(), props: { ...source.props } };
		setFormDesigner((prev) => {
			const index = prev.formBody.findIndex((node) => node.id === nodeId);
			const nextBody = [...prev.formBody];
			nextBody.splice(index + 1, 0, copy);
			return { ...prev, formBody: nextBody, selectedNode: copy };
		});
	}

	function getSelectedNodeProps(): { _props: Props; values: Record<string, any> } {
		if (!selectedNode) return { values: rootProps, _props: propsNodeNotSelected };
		return {
			values: formBody.find((node) => node.id === selectedNode.id)?.props || {},
			_props: supportedWidgets.find((widget) => widget.name === selectedNode.name)?.props || {},
		};
	}

	function updateNode(nodeKey: string, props: Props) {
		const now = Date.now();
		if (now - lastPropEdit.current > 1000) pushHistory();
		lastPropEdit.current = now;
		setFormDesigner((prev) => ({
			...prev,
			formBody: prev.formBody.map((node) => ({ ...node, props: node.id === nodeKey ? props : node.props })),
			selectedNode: prev.selectedNode?.id === nodeKey ? { ...prev.selectedNode, props } : prev.selectedNode,
		}));
	}

	function removeNode(nodeKey: string) {
		pushHistory();
		setFormDesigner((prev) => ({ ...prev, selectedNode: null, formBody: prev.formBody.filter((node) => node.id !== nodeKey) }));
	}

	return {
		formBody,
		rootProps,
		removeNode,
		duplicateNode,
		undo,
		redo,
		canUndo: past.length > 0,
		canRedo: future.length > 0,
		updateNode,
		selectedNode,
		insertNewNode,
		handleDragEnd,
		setFormDesigner,
		__setInitialFormBody,
		getSelectedNodeProps,
	};
}
