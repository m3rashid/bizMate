import tailwindcss from '@tailwindcss/vite';
import viteReact from '@vitejs/plugin-react';
import { tanstackStart } from '@tanstack/react-start/plugin/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	server: { port: 3000 },
	resolve: { tsconfigPaths: true },
	plugins: [
		tailwindcss(),
		tanstackStart({
			// static-first: the app subtree is client-only, everything else is prerendered to HTML
			spa: {
				enabled: true,
				// the shell must carry only the root head: /auth has no head of its own, so no
				// route-specific title/meta is baked into the shell and left stale after hydration
				maskPath: '/auth',
			},
			prerender: {
				enabled: true,
				filter: ({ path }) => !path.startsWith('/app') && !path.startsWith('/oauth'),
			},
		}),
		viteReact(),
	],
});
