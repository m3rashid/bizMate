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
