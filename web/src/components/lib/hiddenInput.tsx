export type SecretInputProps = {
	name: string;
	value?: string;
};

// a hidden field is a value the designer sets, not something the filler sees
export function HiddenInput({ name, value }: SecretInputProps) {
	return <input type='hidden' name={name} value={value ?? ''} />;
}
