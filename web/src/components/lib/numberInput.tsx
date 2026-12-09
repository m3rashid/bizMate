'use client';

import { Input, InputProps } from '@/components/lib/input';

export function NumberInput(props: InputProps) {
	return <Input {...props} type='number' />;
}
