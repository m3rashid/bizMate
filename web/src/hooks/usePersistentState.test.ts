import { describe, expect, it } from 'vitest';
import { readStored, writeStored } from './usePersistentState';

function memoryStorage(): Storage {
	const map = new Map<string, string>();
	return {
		get length() {
			return map.size;
		},
		clear: () => map.clear(),
		getItem: (key: string) => map.get(key) ?? null,
		key: (index: number) => Array.from(map.keys())[index] ?? null,
		removeItem: (key: string) => void map.delete(key),
		setItem: (key: string, value: string) => void map.set(key, value),
	};
}

const brokenStorage = {
	getItem: () => {
		throw new Error('denied');
	},
	setItem: () => {
		throw new Error('quota');
	},
	removeItem: () => {
		throw new Error('denied');
	},
} as unknown as Storage;

describe('persistent storage helpers', () => {
	it('round-trips a value', () => {
		const storage = memoryStorage();
		writeStored(storage, 'k', JSON.stringify({ open: true }));
		expect(readStored(storage, 'k')).toBe('{"open":true}');
	});

	it('removes the key for a null value', () => {
		const storage = memoryStorage();
		writeStored(storage, 'k', 'x');
		writeStored(storage, 'k', null);
		expect(readStored(storage, 'k')).toBeNull();
	});

	it('returns null without storage', () => {
		expect(readStored(undefined, 'k')).toBeNull();
	});

	it('never throws when storage is unavailable or full', () => {
		expect(readStored(brokenStorage, 'k')).toBeNull();
		expect(() => writeStored(brokenStorage, 'k', 'x')).not.toThrow();
	});
});
