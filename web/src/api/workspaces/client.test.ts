import { describe, expect, it } from 'vitest';
import { workspaceMemberOptions } from './members';

describe('workspaceMemberOptions', () => {
	it('keeps unique names plain and disambiguates collisions with a short id', () => {
		const options = workspaceMemberOptions([
			{ id: 'aaaaaaaa-1111', name: 'Alice' },
			{ id: 'bbbbbbbb-2222', name: 'Bob' },
			{ id: 'cccccccc-3333', name: 'Bob' },
		]);
		expect(options).toEqual([
			{ label: 'Alice', value: 'aaaaaaaa-1111' },
			{ label: 'Bob (bbbbbbbb)', value: 'bbbbbbbb-2222' },
			{ label: 'Bob (cccccccc)', value: 'cccccccc-3333' },
		]);
	});
});
