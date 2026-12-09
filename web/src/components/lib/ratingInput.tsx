'use client';

import StarIcon from '@heroicons/react/24/solid/StarIcon';

export type RatingInputProps = {
	name: string;
	label?: string;
	required?: boolean;
	max?: number;
	descriptionText?: string;
	defaultValue?: number;
};

export function RatingInput({ name, label, required, max = 5, descriptionText, defaultValue }: RatingInputProps) {
	const stars = Array.from({ length: Math.max(1, max) }, (_, index) => index + 1);

	return (
		<fieldset className='w-full'>
			{label ? (
				<label htmlFor={name} className='block text-sm font-medium leading-6 text-gray-900'>
					{label}&nbsp;<span className='text-red-500'>{required ? '*' : ''}</span>
				</label>
			) : null}
			{descriptionText ? <p className='mt-1 text-sm text-gray-500'>{descriptionText}</p> : null}
			<div className='mt-1 flex items-center gap-1'>
				{stars.map((star) => (
					<label key={star} className='cursor-pointer'>
						<input
							type='radio'
							name={name}
							value={star}
							required={required}
							defaultChecked={defaultValue === star}
							className='peer sr-only'
						/>
						<StarIcon className='h-8 w-8 text-gray-300 transition-colors hover:text-yellow-300 peer-checked:text-yellow-400' />
						<span className='sr-only'>{star}</span>
					</label>
				))}
			</div>
		</fieldset>
	);
}
