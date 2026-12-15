import { describe, expect, it } from 'vitest';
import { cn } from './helpers';

describe('cn', () => {
	it('joins the truthy class names', () => {
		const hidden = false;
		const result = cn('alpha', hidden && 'nope', undefined, 'beta');
		expect(result).toContain('alpha');
		expect(result).toContain('beta');
		expect(result).not.toContain('nope');
	});
});
