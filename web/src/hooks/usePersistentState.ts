'use client';

import { Dispatch, SetStateAction, useEffect, useState } from 'react';

// storage access is best effort: private mode, a full quota or a disabled
// storage must never break the page
export function readStored(storage: Storage | undefined, key: string): string | null {
	try {
		return storage?.getItem(key) ?? null;
	} catch {
		return null;
	}
}

export function writeStored(storage: Storage | undefined, key: string, value: string | null) {
	try {
		if (value === null) storage?.removeItem(key);
		else storage?.setItem(key, value);
	} catch {
		// ignore: persistence is a convenience, not a requirement
	}
}

// Reads localStorage only after mount. The server and the first client render
// both use `initial`, so hydration always matches; the stored value applies on
// the render after mount.
export function usePersistentState<T>(key: string, initial: T): [T, Dispatch<SetStateAction<T>>] {
	const [value, setValue] = useState<T>(initial);
	const [hydratedKey, setHydratedKey] = useState<string | null>(null);

	useEffect(() => {
		const storage = typeof window === 'undefined' ? undefined : window.localStorage;
		const raw = readStored(storage, key);
		if (raw !== null) {
			try {
				setValue(JSON.parse(raw) as T);
			} catch {
				// a corrupt entry falls back to the initial value
			}
		}
		setHydratedKey(key);
	}, [key]);

	useEffect(() => {
		// skip until the read above has applied, or the write would clobber the stored value
		if (hydratedKey !== key) return;
		const storage = typeof window === 'undefined' ? undefined : window.localStorage;
		writeStored(storage, key, JSON.stringify(value) ?? null);
	}, [hydratedKey, key, value]);

	return [value, setValue];
}

// Removes every stored key with the given prefix (best effort, like the rest of this module).
export function clearStoredPrefix(storage: Storage | undefined, prefix: string) {
	try {
		if (!storage) return;
		const keys: string[] = [];
		for (let i = 0; i < storage.length; i++) {
			const key = storage.key(i);
			if (key?.startsWith(prefix)) keys.push(key);
		}
		for (const key of keys) storage.removeItem(key);
	} catch {
		// ignore: persistence is a convenience, not a requirement
	}
}
