import { describe, expect, it } from 'vitest';
import { cn, describeUserAgent } from './helpers';

describe('cn', () => {
	it('joins the truthy class names', () => {
		const hidden = false;
		const result = cn('alpha', hidden && 'nope', undefined, 'beta');
		expect(result).toContain('alpha');
		expect(result).toContain('beta');
		expect(result).not.toContain('nope');
	});
});

describe('describeUserAgent', () => {
	it('names the browser and the platform', () => {
		const chromeOnMac = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/159.0.0.0 Safari/537.36';
		expect(describeUserAgent(chromeOnMac)).toBe('Chrome on macOS');
	});

	it('falls back to the raw string when nothing is recognized', () => {
		expect(describeUserAgent('some-agent/1.0')).toBe('some-agent/1.0');
		expect(describeUserAgent('')).toBe('');
	});
});
