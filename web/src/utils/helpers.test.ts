import { describe, expect, it } from 'vitest';
import { cn } from './helpers';

describe('cn', () => {
	it('joins the truthy class names', () => {
		const result = cn('alpha', false && 'nope', undefined, 'beta');
		expect(result).toContain('alpha');
		expect(result).toContain('beta');
		expect(result).not.toContain('nope');
	});
});
