import { DependencyList, useEffect, useRef } from 'react';

// useDebouncedEffect runs the latest effect once deps stop changing for delay ms; for search-as-you-type.
export function useDebouncedEffect(effect: () => void, deps: DependencyList, delay = 300) {
	const latest = useRef(effect);
	latest.current = effect;
	useEffect(() => {
		const timer = setTimeout(() => latest.current(), delay);
		return () => clearTimeout(timer);
		// the caller controls the debounce inputs; delay is the only extra dependency
		// eslint-disable-next-line react-hooks/exhaustive-deps
	}, [...deps, delay]);
}
