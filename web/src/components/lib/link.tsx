import { useRouter } from '@tanstack/react-router';
import type { AnchorHTMLAttributes, MouseEvent, PropsWithChildren } from 'react';

type LinkProps = PropsWithChildren<AnchorHTMLAttributes<HTMLAnchorElement> & { href: string }>;

// Client-side navigation for internal hrefs, browser default for external ones.
// shortcut: href-based; migrate to typed <Link to> per route when the route tree is stable.
export default function Link({ href, children, onClick, ...rest }: LinkProps) {
	const router = useRouter();

	function handleClick(event: MouseEvent<HTMLAnchorElement>) {
		onClick?.(event);
		if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
		if (!href.startsWith('/') || rest.target === '_blank') return;
		event.preventDefault();
		router.navigate({ href });
	}

	return (
		<a href={href} onClick={handleClick} {...rest}>
			{children}
		</a>
	);
}
