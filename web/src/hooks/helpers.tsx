import { searchParamsFromSearch } from '@/utils/helpers';
import { useNavigate, useSearch, useLocation } from '@tanstack/react-router';


export function useSearchParamsState(queryKey: string, inititalState: string) {
	const navigate = useNavigate();
	const pathname = useLocation({ select: (location) => location.pathname });
	const params = searchParamsFromSearch(useSearch({ strict: false }));

	function setState(_newVal: string | ((prevState: string) => string)) {
		const current = new URLSearchParams(Array.from(params.entries()));
		const newVal = typeof _newVal === 'function' ? _newVal(current.get(queryKey) || inititalState) : _newVal;
		current.set(queryKey, newVal);
		const search = current.toString();
		const query = search ? `?${search}` : '';
		navigate({ href: `${pathname}${query}` });
	}

	return [params.get(queryKey) || inititalState, setState] as const;
}
