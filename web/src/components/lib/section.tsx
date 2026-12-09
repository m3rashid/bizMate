export type SectionHeadingProps = {
	text: string;
	description?: string;
};

export function SectionHeading({ text, description }: SectionHeadingProps) {
	return (
		<div className='w-full border-b border-gray-200 pb-1'>
			<h3 className='text-lg font-semibold text-gray-900'>{text}</h3>
			{description ? <p className='mt-1 text-sm text-gray-500'>{description}</p> : null}
		</div>
	);
}

export function Divider() {
	return <hr className='my-2 w-full border-gray-200' />;
}

export type PageBreakProps = {
	title?: string;
	nextText?: string;
	previousText?: string;
};

export function PageBreak({ title }: PageBreakProps) {
	return (
		<div className='my-2 flex w-full items-center gap-2 text-xs text-gray-500'>
			<hr className='flex-1 border-dashed border-gray-300' />
			<span className='font-medium uppercase tracking-wide'>{title || 'Page break'}</span>
			<hr className='flex-1 border-dashed border-gray-300' />
		</div>
	);
}

export function PageSection({ hidden, inactive, children }: { hidden?: boolean; inactive?: boolean; children?: React.ReactNode }) {
	return (
		<div className={hidden ? 'hidden' : ''} data-form-inactive={inactive ? 'true' : undefined}>
			{children}
		</div>
	);
}
